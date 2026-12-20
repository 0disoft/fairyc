package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type DispatchBranch struct {
	DecidingFloors  []string       `json:"decidingFloors,omitempty"`
	Feature         string         `json:"feature"`
	Probe           string         `json:"probe"`
	Floors          DispatchFloors `json:"byteFloors"`
	MinimumBytes    int            `json:"minimumBytes"`
	MinimumElements int            `json:"minimumElements,omitempty"`
	features        string
}

type DispatchFloors struct {
	Hardware    int `json:"hardware"`
	Global      int `json:"global"`
	Function    int `json:"function"`
	Variant     int `json:"variant"`
	ScanDefault int `json:"scanDefault"`
	Mask        int `json:"mask"`
}

type DispatchDetails struct {
	Target       target.ID        `json:"target"`
	Extent       string           `json:"extent"`
	Parameter    int              `json:"parameter"`
	ElementBytes int              `json:"elementBytes,omitempty"`
	Scan         bool             `json:"scan"`
	Branches     []DispatchBranch `json:"branches"`
	Fallback     string           `json:"fallback"`
}

func dispatchVariants(id target.ID) []DispatchBranch {
	var result []DispatchBranch
	for _, policy := range hardware.DispatchVariants(id) {
		feature, _ := hardware.Lookup(policy.Feature)
		attrs := feature.LLVM
		// SVE clones are available only through automatic dispatch.
		switch policy.Feature {
		case "sve2":
			attrs = "+sve,+sve2"
		case "sve":
			attrs = "+sve"
		}
		result = append(result, DispatchBranch{Feature: policy.Feature, Probe: "fy_cpu_has_" + policy.Feature, features: attrs, Floors: DispatchFloors{Hardware: policy.MinimumBytes}})
	}
	return result
}

// Clone the verified definition inside its own cache unit. All variants
// share the baseline ABI. Recursive calls still use the public dispatcher.
func (b *builder) dispatch(f *mir.Function) {
	plan := dispatchPolicy(b.Target, f, b.dispatchMin, b.dispatchFloors)
	variants := plan.Branches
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
	index := plan.Parameter
	size := ""
	if plan.Extent == "view" {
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
		probe := v.Probe
		b.unit.Declarations[probe] = "declare i32 @" + probe + "()"
		if size != "" {
			fmt.Fprintf(&out, "  %%big%d = icmp uge i64 %s, %d\n  br i1 %%big%d, label %%probe%d, label %%next%d\nprobe%d:\n", i, size, v.MinimumElements, i, i, i, i)
		}
		fmt.Fprintf(&out, "  %%cpu%d = call i32 @%s()\n  %%has%d = icmp ne i32 %%cpu%d, 0\n  br i1 %%has%d, label %%use%d, label %%next%d\nuse%d:\n", i, probe, i, i, i, i, i, i)
		call(v.Feature)
		fmt.Fprintf(&out, "next%d:\n", i)
	}
	call(plan.Fallback)
	out.WriteString("}\n")
	for _, v := range append(variants, DispatchBranch{Feature: plan.Fallback}) {
		attr := ""
		if v.features != "" {
			attr = fmt.Sprintf(" \"target-features\"=%q", v.features)
		}
		if v.Feature == "avx512f" {
			attr += " \"prefer-vector-width\"=\"512\""
		}
		inline := "noinline"
		if v.Feature == plan.Fallback && plan.Scan {
			inline = "alwaysinline"
		}
		fmt.Fprintf(&out, "define internal %s @%s.%s(%s) %s%s {%s\n", result, name, v.Feature, params, inline, attr, body)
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

func maskFloor(f *mir.Function) int {
	for _, block := range f.Blocks {
		for _, op := range block.Operations {
			if op.Kind == mir.OperationMemory && op.Operator == "simd::mask_bits" {
				return 4 * hir.SIMDBytes(op.OwnerType)
			}
		}
	}
	return 0
}

func dispatchPolicy(id target.ID, f *mir.Function, floor int, floors map[string]int) DispatchDetails {
	index, stride, view := dispatchExtent(f)
	p := DispatchDetails{Target: id, Parameter: index, Extent: "none", Scan: scanKernel(f), Branches: dispatchVariants(id), Fallback: "base"}
	if index >= 0 {
		p.ElementBytes = stride
		p.Extent = "byte-count"
		if view {
			p.Extent = "view"
		}
	}
	mask := maskFloor(f)
	for i := range p.Branches {
		p.Branches[i].Floors.Mask = mask
	}
	p.setThresholds(f.Name, floor, floors)
	return p
}

// CandidateElements returns the emitted size gates in probe order for a tuning trial.
func (p DispatchDetails) CandidateElements(name string, floor int, floors map[string]int) []int {
	if p.Parameter < 0 {
		return nil
	}
	p.Branches = append([]DispatchBranch(nil), p.Branches...)
	p.setThresholds(name, floor, floors)
	var gates []int
	for _, v := range p.Branches {
		gates = append(gates, v.MinimumElements)
	}
	return gates
}

func (p DispatchDetails) setThresholds(name string, floor int, floors map[string]int) {
	for i := range p.Branches {
		v := &p.Branches[i]
		b := &v.Floors
		b.Global, b.Function, b.Variant, b.ScanDefault = floor, floors[name], floors[name+"@"+v.Feature], 0
		configured := max(b.Global, b.Function, b.Variant)
		if configured == 0 && p.Scan {
			b.ScanDefault = 8192
		}
		v.MinimumBytes = max(configured, b.ScanDefault, b.Hardware, b.Mask)
		if p.Parameter >= 0 {
			v.MinimumElements = (v.MinimumBytes + p.ElementBytes - 1) / p.ElementBytes
		}
	}
}

func (p DispatchDetails) Thresholds() map[string]int {
	out := map[string]int{}
	for _, v := range p.Branches {
		out[v.Feature] = v.MinimumBytes
	}
	return out
}

func DispatchThresholds(id target.ID, f *mir.Function) map[string]int {
	return TunedThresholds(id, f, 0)
}
func TunedThresholds(id target.ID, f *mir.Function, floor int) map[string]int {
	return DispatchPlan(id, f, floor, nil)
}
func DispatchPlan(id target.ID, f *mir.Function, floor int, floors map[string]int) map[string]int {
	return dispatchPolicy(id, f, floor, floors).Thresholds()
}

func ExplainDispatch(id target.ID, f *mir.Function, floor int, floors map[string]int) DispatchDetails {
	p := dispatchPolicy(id, f, floor, floors)
	if p.Parameter < 0 {
		return p
	}
	for i := range p.Branches {
		v := &p.Branches[i]
		b := v.Floors
		for _, candidate := range []struct {
			name  string
			bytes int
		}{
			{"hardware", b.Hardware}, {"global", b.Global}, {"function", b.Function},
			{"variant", b.Variant}, {"scanDefault", b.ScanDefault}, {"mask", b.Mask},
		} {
			if candidate.bytes == v.MinimumBytes {
				v.DecidingFloors = append(v.DecidingFloors, candidate.name)
			}
		}
	}
	return p
}
