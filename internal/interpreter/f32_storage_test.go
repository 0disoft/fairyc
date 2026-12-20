package interpreter

import (
	"path/filepath"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestV312F32Storage(t *testing.T) {
	root, err := filepath.Abs("../../examples/f32_storage")
	if err != nil {
		t.Fatal(err)
	}
	w, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := workspacecompiler.CheckForTarget(w, target.X8664LinuxGNU)
	if err != nil || !checked.Verified {
		t.Fatalf("check: %v %v %v", err, checked.Semantic.Diagnostics, checked.Semantic.Unsupported)
	}
	prepared, err := prepareProgram(checked.MIR)
	if err != nil {
		t.Fatal(err)
	}
	options, err := (Options{}).normalized()
	if err != nil {
		t.Fatal(err)
	}
	id, err := w.RootPackageID()
	if err != nil {
		t.Fatal(err)
	}
	fn := prepared.byName[hir.QualifiedModulePath(id, "main::sample")]
	if fn == nil {
		t.Fatal("missing sample")
	}
	for _, bits := range []uint64{0, 0x80000000, 1, 0x40c80000, 0x7f800000, 0x7fc12345} {
		for i, want := range []uint64{0x3fa00000, bits, 0x40600000, 0} {
			engine := executionState{
				usize: prepared.usize, byName: prepared.byName, bySymbol: prepared.bySymbol,
				structTypes: prepared.structTypes, steps: options.MaxSteps, copyUnits: options.MaxCopyUnits,
				callDepthLimit: options.MaxCallDepth, context: options.Context,
			}
			got, err := engine.call(fn, []runtimeValue{unsignedRuntimeValue(hir.TypeU32, uint64(i)), {kind: valueStorageScalar, typ: hir.TypeF32, scalar: bits}}, 0)
			if err != nil {
				t.Fatal(err)
			}
			if i == 3 {
				if got.trapCategory != "bounds" {
					t.Fatalf("missing bounds trap: %+v", got)
				}
				continue
			}
			if got.trapCategory != "" || got.value.kind != valueStorageScalar || got.value.typ != hir.TypeF32 || got.value.scalar != want {
				t.Fatalf("sample(%d,%08x) = %+v, want %08x", i, bits, got, want)
			}
		}
	}
}
