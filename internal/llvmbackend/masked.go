package llvmbackend

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func (b *builder) maskedVector(o mir.Operation, args [3]string) string {
	return b.vectorAccess(o, args, false)
}
func (b *builder) vectorAccess(o mir.Operation, args [3]string, tail bool) string {
	lane, n := hir.SIMDShape(o.OwnerType)
	x, y := args[0], args[1]
	bounded := o.Operator == "simd::read" || o.Operator == "simd::write"
	if bounded && !tail {
		if b.proof.fullVector(o, n) {
			data := b.temp("extractvalue %s %s, 0", viewIR, x)
			ptr := b.temp("getelementptr %s, ptr %s, i64 %s", b.typ(lane), data, y)
			b.unit.ProvenBounds++
			return b.temp("load %s, ptr %s, align 1", b.typ(o.OwnerType), ptr)
		}
		length := b.temp("extractvalue %s %s, 1", viewIR, x)
		data := b.temp("extractvalue %s %s, 0", viewIR, x)
		off := b.temp("select i1 %s, i64 %s, i64 %s", b.temp("icmp ult i64 %s, %s", y, length), y, length)
		x = b.temp("getelementptr %s, ptr %s, i64 %s", b.typ(lane), data, off)
		y = args[2]
		remaining := b.temp("sub i64 %s, %s", length, off)
		return b.boundedVector(o, x, y, remaining, n)
	}
	if o.Operator == "simd::tail_mask" {
		return b.tailMask(x, n)
	}
	vec := b.typ(o.OwnerType)
	kind := "i"
	if hir.IsFloatScalar(lane) {
		kind = "f"
	}
	suffix := fmt.Sprintf("v%d%s%d", n, kind, hir.SIMDMaskBits(o.OwnerType))
	maskType := fmt.Sprintf("<%d x i1>", n)
	mask := args[len(o.Operands)-1]
	if n != 64 {
		mask = b.temp("trunc i64 %s to i%d", mask, n)
	}
	mask = b.temp("bitcast i%d %s to %s", n, mask, maskType)
	switch o.Operator {
	case "simd::mask_select":
		return b.temp("select %s %s, %s %s, %s %s", maskType, mask, vec, x, vec, y)
	case "simd::masked_load", "simd::read":
		if !bounded {
			b.guardPointer(x, 1)
		}
		name := "llvm.masked.load." + suffix + ".p0"
		b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(ptr, i32 immarg, %s, %s)", vec, name, maskType, vec)
		return b.temp("call %s @%s(ptr %s, i32 1, %s %s, %s zeroinitializer)", vec, name, x, maskType, mask, vec)
	case "simd::masked_store", "simd::write":
		if !bounded {
			b.guardPointer(x, 1)
		}
		name := "llvm.masked.store." + suffix + ".p0"
		b.unit.Declarations[name] = fmt.Sprintf("declare void @%s(%s, ptr, i32 immarg, %s)", name, vec, maskType)
		b.line("  call void @%s(%s %s, ptr %s, i32 1, %s %s)", name, vec, y, x, maskType, mask)
		return ""
	}
	if b.avx512 {
		name := "llvm.x86.avx512.mask." + o.Operator[6:] + "." + suffix
		b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(%s, %s, %s)", vec, name, vec, vec, maskType)
		return b.temp("call %s @%s(%s %s, %s zeroinitializer, %s %s)", vec, name, vec, x, vec, maskType, mask)
	}
	// Baseline targets use a private entry-block slot, reused across iterations.
	slot := b.scratch(o.OwnerType)
	if o.Operator == "simd::compress" {
		name := "llvm.masked.compressstore." + suffix + ".p0"
		b.unit.Declarations[name] = fmt.Sprintf("declare void @%s(%s, ptr, %s)", name, vec, maskType)
		b.line("  store %s zeroinitializer, ptr %s, align 8", vec, slot)
		b.line("  call void @%s(%s %s, ptr %s, %s %s)", name, vec, x, slot, maskType, mask)
		return b.temp("load %s, ptr %s, align 8", vec, slot)
	}
	name := "llvm.masked.expandload." + suffix + ".p0"
	b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(ptr, %s, %s)", vec, name, maskType, vec)
	b.line("  store %s %s, ptr %s, align 8", vec, x, slot)
	return b.temp("call %s @%s(ptr %s, %s %s, %s zeroinitializer)", vec, name, slot, maskType, mask, vec)
}

func (b *builder) tailMask(x string, n int) string {
	// Keep the shift in range even for 64 active lanes.
	full := b.temp("icmp uge i64 %s, %d", x, n)
	count := b.temp("select i1 %s, i64 0, i64 %s", full, x)
	low := b.temp("sub i64 %s, 1", b.temp("shl i64 1, %s", count))
	return b.temp("select i1 %s, i64 %d, i64 %s", full, (uint64(1)<<n)-1, low)
}

// Keep the partial-access mask off the complete-vector path. Both branches
// use a clamped offset and unaligned accesses, including empty views.
func (b *builder) boundedVector(o mir.Operation, ptr, value, remaining string, n int) string {
	full := b.temp("icmp uge i64 %s, %d", remaining, n)
	id := b.next
	vec := b.typ(o.OwnerType)
	b.line("  br i1 %s, label %%full%d, label %%partial%d", full, id, id)
	b.line("full%d:", id)
	var whole string
	if o.Operator == "simd::read" {
		whole = b.temp("load %s, ptr %s, align 1", vec, ptr)
	} else {
		b.line("  store %s %s, ptr %s, align 1", vec, value, ptr)
	}
	b.line("  br label %%joined%d", id)
	b.line("partial%d:", id)
	args := [3]string{ptr, value}
	args[len(o.Operands)-1] = b.tailMask(remaining, n)
	partial := b.vectorAccess(o, args, true)
	b.line("  br label %%joined%d", id)
	b.line("joined%d:", id)
	if whole == "" {
		return ""
	}
	return b.temp("phi %s [ %s, %%full%d ], [ %s, %%partial%d ]", vec, whole, id, partial, id)
}
