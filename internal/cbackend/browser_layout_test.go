package cbackend

import (
	"fmt"
	"github.com/0disoft/fairyc/internal/mir"
	"testing"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/target"
)

func TestStorageLayoutUsesEngineWidth(t *testing.T) {
	for id, want := range map[target.ID]uint64{target.Wasm32Emscripten: 4, target.X8664LinuxGNU: 8} {
		spec, _ := target.Lookup(id)
		e, err := layout.New(spec)
		if err != nil {
			t.Fatal(err)
		}
		r, err := preparedStorageLayout(hir.TypeUSize, e, nil, nil, nil, nil, nil, nil)
		if err != nil || r.Target != id || r.SizeBytes != want || r.AlignmentBytes != want {
			t.Fatal(r, err)
		}
		if _, err := cabi.New(spec); (err == nil) != (id == target.X8664LinuxGNU) {
			t.Fatal(id, err)
		}
	}
}

func TestBrowserCheckedArithmetic(t *testing.T) {
	ops := []mir.Operand{{Kind: mir.OperandUSize, U64: 1073741824}, {Kind: mir.OperandUSize, U64: 4}}
	for id, bits := range map[target.ID]uint64{target.Wasm32Emscripten: 32, target.X8664LinuxGNU: 64} {
		shift, err := shiftCWidth(hir.TypeUSize, id)
		if err != nil || shift != fmt.Sprintf("((uintptr_t)UINT64_C(%d))", bits) {
			t.Fatal(id, shift, err)
		}
		if literalCheckedOverflow(target.USize(id), hir.TypeUSize, "*", "checked-arithmetic", ops) != (bits == 32) {
			t.Fatal(id)
		}
	}
}
