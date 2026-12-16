package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

func (b *builder) vectorOp(o mir.Operation, args [3]string) string {
	lane, n := hir.SIMDShape(o.OwnerType)
	width := hir.SIMDMaskBits(o.OwnerType)
	vec, elem := b.typ(o.OwnerType), b.typ(lane)
	bits := fmt.Sprintf("<%d x i%d>", n, width)
	suffix := fmt.Sprintf("v%di%d", n, width)
	if hir.IsFloatScalar(lane) {
		suffix = fmt.Sprintf("v%df%d", n, width)
	}
	x, y, z := args[0], args[1], args[2]
	switch o.Operator {
	case "simd::reduce_add":
		if !hir.IsFloatScalar(lane) {
			name := "llvm.vector.reduce.add." + suffix
			b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(%s)", elem, name, vec)
			return b.temp("call %s @%s(%s %s)", elem, name, vec, x)
		}
		sum := b.temp("extractelement %s %s, i32 0", vec, x)
		for i := 1; i < n; i++ {
			sum = b.temp("fadd %s %s, %s", elem, sum, b.temp("extractelement %s %s, i32 %d", vec, x, i))
		}
		return sum
	case "simd::min", "simd::max":
		cmp := sign(lane) + "lt"
		if hir.IsFloatScalar(lane) {
			cmp = "olt"
		}
		if o.Operator == "simd::max" {
			cmp = cmp[:1] + "gt"
		}
		inst := "icmp"
		if hir.IsFloatScalar(lane) {
			inst = "fcmp"
		}
		pred := b.temp("%s %s %s %s, %s", inst, cmp, vec, x, y)
		return b.temp("select <%d x i1> %s, %s %s, %s %s", n, pred, vec, x, vec, y)
	case "simd::add_sat", "simd::sub_sat":
		name := "llvm." + sign(lane) + o.Operator[6:9] + ".sat." + suffix
		b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(%s, %s)", vec, name, vec, vec)
		return b.temp("call %s @%s(%s %s, %s %s)", vec, name, vec, x, vec, y)
	case "simd::fma":
		name := "llvm.fma." + suffix
		b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(%s, %s, %s)", vec, name, vec, vec, vec)
		return b.temp("call %s @%s(%s %s, %s %s, %s %s)", vec, name, vec, x, vec, y, vec, z)
	case "simd::mask_bits":
		if bits != vec {
			x = b.temp("bitcast %s %s to %s", vec, x, bits)
		}
		mask := b.temp("icmp slt %s %s, zeroinitializer", bits, x)
		v := b.temp("bitcast <%d x i1> %s to i%d", n, mask, n)
		if n == 64 {
			return v
		}
		return b.temp("zext i%d %s to i64", n, v)
	case "simd::gather":
		b.guardPointer(x, 1)
		// Negative i32 indices become large unsigned values. Keep the signed
		// check as well for lengths greater than INT64_MAX.
		idx := b.temp("sext <8 x i32> %s to <8 x i64>", y)
		first := b.temp("insertelement <8 x i64> poison, i64 %s, i32 0", z)
		limit := b.temp("shufflevector <8 x i64> %s, <8 x i64> poison, <8 x i32> zeroinitializer", first)
		valid := b.temp("and <8 x i1> %s, %s", b.temp("icmp ult <8 x i64> %s, %s", idx, limit), b.temp("icmp sge <8 x i32> %s, zeroinitializer", y))
		if b.avx2 {
			const name = "llvm.x86.avx2.gather.d.d.256"
			b.unit.Declarations[name] = "declare <8 x i32> @llvm.x86.avx2.gather.d.d.256(<8 x i32>, ptr, <8 x i32>, <8 x i32>, i8 immarg)"
			mask := b.temp("sext <8 x i1> %s to <8 x i32>", valid)
			data := b.temp("call <8 x i32> @%s(<8 x i32> zeroinitializer, ptr %s, <8 x i32> %s, <8 x i32> %s, i8 4)", name, x, y, mask)
			if bits != vec {
				return b.temp("bitcast %s %s to %s", bits, data, vec)
			}
			return data
		}
		ptrs := b.temp("getelementptr %s, ptr %s, <8 x i32> %s", elem, x, y)
		name := "llvm.masked.gather." + suffix + ".v8p0"
		b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(<8 x ptr>, i32 immarg, <8 x i1>, %s)", vec, name, vec)
		return b.temp("call %s @%s(<8 x ptr> %s, i32 1, <8 x i1> %s, %s zeroinitializer)", vec, name, ptrs, valid, vec)
	case "simd::shuffle":
		if b.Target == target.AArch64LinuxGNU && lane == hir.TypeU8 && n == 16 {
			const name = "llvm.aarch64.neon.tbl1.v16i8"
			b.unit.Declarations[name] = "declare <16 x i8> @llvm.aarch64.neon.tbl1.v16i8(<16 x i8>, <16 x i8>)"
			return b.temp("call <16 x i8> @%s(<16 x i8> %s, <16 x i8> %s)", name, x, y)
		}
		if b.avx2 && n == 8 && width == 32 {
			if bits != vec {
				x = b.temp("bitcast %s %s to %s", vec, x, bits)
			}
			const name = "llvm.x86.avx2.permd"
			b.unit.Declarations[name] = "declare <8 x i32> @llvm.x86.avx2.permd(<8 x i32>, <8 x i32>)"
			perm := b.temp("call %s @%s(%s %s, %s %s)", bits, name, bits, x, bits, y)
			valid := b.temp("icmp ult %s %s, <%s>", bits, y, strings.Repeat("i32 8, ", 7)+"i32 8")
			result := b.temp("select <8 x i1> %s, %s %s, %s zeroinitializer", valid, bits, perm, bits)
			if bits != vec {
				return b.temp("bitcast %s %s to %s", bits, result, vec)
			}
			return result
		}
		result := "poison"
		for i := 0; i < n; i++ {
			idx := b.temp("extractelement %s %s, i32 %d", bits, y, i)
			valid := b.temp("icmp ult i%d %s, %d", width, idx, n)
			value := b.temp("extractelement %s %s, i%d %s", vec, x, width, idx)
			value = b.temp("select i1 %s, %s %s, %s zeroinitializer", valid, elem, value, elem)
			result = b.temp("insertelement %s %s, %s %s, i32 %d", vec, result, elem, value, i)
		}
		return result
	}
	b.fail("unsupported vector operation %s", o.Operator)
	return ""
}

func (b *builder) byteDot(x, y string) string {
	n := 16
	var product string
	if b.dotprod {
		n = 4
		const dot = "llvm.aarch64.neon.udot.v4i32.v16i8"
		b.unit.Declarations[dot] = "declare <4 x i32> @llvm.aarch64.neon.udot.v4i32.v16i8(<4 x i32>, <16 x i8>, <16 x i8>)"
		product = b.temp("call <4 x i32> @%s(<4 x i32> zeroinitializer, <16 x i8> %s, <16 x i8> %s)", dot, x, y)
	} else {
		widen := func(v string) string { return b.temp("zext <16 x i8> %s to <16 x i32>", v) }
		product = b.temp("mul <16 x i32> %s, %s", widen(x), widen(y))
	}
	name := fmt.Sprintf("llvm.vector.reduce.add.v%di32", n)
	b.unit.Declarations[name] = fmt.Sprintf("declare i32 @%s(<%d x i32>)", name, n)
	return b.temp("call i32 @%s(<%d x i32> %s)", name, n, product)
}
