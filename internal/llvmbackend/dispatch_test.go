package llvmbackend

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
	"slices"
	"testing"
)

func TestDispatchScanFloors(t *testing.T) {
	f := &mir.Function{Name: "scan", ResultType: hir.TypeUSize, ParameterTypes: []hir.Type{hir.SharedBorrow(hir.TypeByteSlice), hir.TypeU8}, Blocks: []mir.Block{{Operations: []mir.Operation{
		{Kind: mir.OperationMemory, Operator: "simd::mask_bits", OwnerType: hir.ParseType("u8x16")},
		{Kind: mir.OperationMemory, Operator: "bits::trailing_zeros"},
	}}}}
	for _, tc := range []struct {
		global, local, isa, want int
		sources                  []string
	}{
		{0, 0, 0, 8192, []string{"scanDefault"}},
		{0, 0, 1, 64, []string{"mask"}},
		{128, 64, 128, 128, []string{"global", "variant"}},
		{32, 512, 128, 512, []string{"function"}},
	} {
		p := ExplainDispatch(target.X8664LinuxGNU, f, tc.global, map[string]int{"scan": tc.local, "scan@avx2": tc.isa})
		if !p.Scan || len(p.Branches) != 2 {
			t.Fatal(p)
		}
		v := p.Branches[1]
		if v.Feature != "avx2" || v.Floors.Mask != 64 || v.MinimumElements != tc.want || !slices.Equal(v.DecidingFloors, tc.sources) {
			t.Fatal(v)
		}
		if tc.isa == 1 && p.Branches[0].MinimumBytes != 8192 {
			t.Fatal(p)
		}
	}
}

func TestDispatchByteCount(t *testing.T) {
	f := &mir.Function{ParameterTypes: []hir.Type{hir.TypeI32, hir.TypeUSize}}
	for id, want := range map[target.ID][]int{target.X8664LinuxGNU: {1024, 32}, target.AArch64LinuxGNU: {128, 64}, target.RISCV64LinuxGNU: {64}} {
		p := ExplainDispatch(id, f, 0, nil)
		if p.Extent != "byte-count" || p.Parameter != 1 || p.ElementBytes != 1 || len(p.Branches) != len(want) {
			t.Fatal(p)
		}
		for i, v := range p.Branches {
			if v.MinimumElements != want[i] || !slices.Equal(v.DecidingFloors, []string{"hardware"}) {
				t.Fatal(id, v)
			}
		}
	}
}
