package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type variant struct {
	name, features string
	minimum        int
}

func dispatchVariants(id target.ID) []variant {
	switch id {
	case target.X8664LinuxGNU:
		var result []variant
		for _, name := range hardware.X86Variants() {
			feature, _ := hardware.Lookup(name)
			result = append(result, variant{name, feature.LLVM, map[string]int{"avx2": 32, "avx512f": 1024}[name]})
		}
		return result
	case target.AArch64LinuxGNU:
		return []variant{{"sve2", "+sve,+sve2", 128}, {"sve", "+sve", 64}}
	case target.RISCV64LinuxGNU:
		return []variant{{"rvv", "+v", 64}}
	default:
		return nil
	}
}

// Clone the verified definition inside its own cache unit. All variants
// share the baseline ABI. Recursive calls still use the public dispatcher.
func (b *builder) dispatch(f *mir.Function) {
	variants := variantsFor(b.Target, f, b.dispatchMin, b.dispatchFloors)
	if len(variants) == 0 {
		return
	}
	result, params := b.boundary(f, nil)
	ret := strings.TrimPrefix(strings.TrimPrefix(result, "signext "), "zeroext ")
	name := b.unit.Symbol
	header := fmt.Sprintf("define %s @%s(%s)", result, name, params)
	body := "\n" + b.unit.Body
	var out strings.Builder
	fmt.Fprintf(&out, "%s {\nentry:\n", header)
	index, stride, view := dispatchExtent(f)
	size := ""
	if view {
		fmt.Fprintf(&out, "  %%extent = extractvalue %s %%a%d, 1\n", viewIR, index)
		size = "%extent"
	} else if index >= 0 {
		size = fmt.Sprintf("%%a%d", index)
	}
	call := func(suffix string) {
		if ret == "void" {
			fmt.Fprintf(&out, "  tail call void @%s.%s(%s)\n  ret void\n", name, suffix, params)
			return
		}
		fmt.Fprintf(&out, "  %%r%s = tail call %s @%s.%s(%s)\n  ret %s %%r%s\n", suffix, result, name, suffix, params, ret, suffix)
	}
	for i, v := range variants {
		probe := "fy_cpu_has_" + v.name
		b.unit.Declarations[probe] = "declare i32 @" + probe + "()"
		if size != "" {
			fmt.Fprintf(&out, "  %%big%d = icmp uge i64 %s, %d\n  br i1 %%big%d, label %%probe%d, label %%next%d\nprobe%d:\n", i, size, (v.minimum+stride-1)/stride, i, i, i, i)
		}
		fmt.Fprintf(&out, "  %%cpu%d = call i32 @%s()\n  %%has%d = icmp ne i32 %%cpu%d, 0\n  br i1 %%has%d, label %%use%d, label %%next%d\nuse%d:\n", i, probe, i, i, i, i, i, i)
		call(v.name)
		fmt.Fprintf(&out, "next%d:\n", i)
	}
	call("base")
	out.WriteString("}\n")
	for _, v := range append(variants, variant{name: "base"}) {
		attr := ""
		if v.features != "" {
			attr = fmt.Sprintf(" \"target-features\"=%q", v.features)
		}
		if v.name == "avx512f" {
			attr += " \"prefer-vector-width\"=\"512\""
		}
		inline := "noinline"
		if v.name == "base" && scanKernel(f) {
			inline = "alwaysinline"
		}
		fmt.Fprintf(&out, "define internal %s @%s.%s(%s) %s%s {%s\n", result, name, v.name, params, inline, attr, body)
	}
	b.unit.Body = out.String()
}

// Prefer the first sized view. With raw data the first usize is a byte count.
func dispatchExtent(f *mir.Function) (int, int, bool) {
	count := -1
	for i, t := range f.ParameterTypes {
		if elem, ok := hir.IndexedViewElement(t); ok {
			switch elem {
			case hir.TypeBool, hir.TypeU8:
				return i, 1, true
			case hir.TypeI32, hir.TypeU32, hir.TypeF32:
				return i, 4, true
			case hir.TypeI64, hir.TypeUSize, hir.TypeF64:
				return i, 8, true
			}
		}
		if count < 0 && t == hir.TypeUSize {
			count = i
		}
	}
	return count, 1, false
}

// For scans, an early hit can make probing more expensive than a baseline
// vector. Delay feature queries until several chunks are available.
func scanKernel(f *mir.Function) bool {
	if f.ResultType != hir.TypeUSize || len(f.ParameterTypes) != 2 || f.ParameterTypes[0] != hir.SharedBorrow(hir.TypeByteSlice) || f.ParameterTypes[1] != hir.TypeU8 || len(f.Blocks) > 128 {
		return false
	}
	mask, first := false, false
	for _, block := range f.Blocks {
		for _, o := range block.Operations {
			if o.Kind != mir.OperationMemory {
				continue
			}
			mask = mask || o.Operator == "simd::mask_bits"
			first = first || o.Operator == "bits::trailing_zeros"
		}
	}
	return mask && first
}
func variantsFor(id target.ID, f *mir.Function, floor int, floors map[string]int) []variant {
	vs := dispatchVariants(id)
	scan := scanKernel(f)
	for i := range vs {
		minimum := max(floor, floors[f.Name+"@"+vs[i].name])
		if minimum == 0 && scan {
			minimum = 8192
		}
		vs[i].minimum = max(vs[i].minimum, minimum)
	}
	for _, block := range f.Blocks {
		for _, op := range block.Operations {
			if op.Kind == mir.OperationMemory && op.Operator == "simd::mask_bits" {
				for i := range vs {
					vs[i].minimum = max(vs[i].minimum, 4*hir.SIMDBytes(op.OwnerType))
				}
				return vs
			}
		}
	}
	return vs
}
func DispatchThresholds(id target.ID, f *mir.Function) map[string]int {
	return TunedThresholds(id, f, 0)
}
func TunedThresholds(id target.ID, f *mir.Function, floor int) map[string]int {
	return DispatchPlan(id, f, floor, nil)
}
func DispatchPlan(id target.ID, f *mir.Function, floor int, floors map[string]int) map[string]int {
	out := map[string]int{}
	for _, v := range variantsFor(id, f, max(floor, floors[f.Name]), floors) {
		out[v.name] = v.minimum
	}
	return out
}
