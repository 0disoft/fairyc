package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestV312BrowserF32Bits(t *testing.T) {
	root, err := filepath.Abs("../../examples/f32_storage")
	if err != nil {
		t.Fatal(err)
	}
	w, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := workspacecompiler.CheckForTarget(w, target.Wasm32Emscripten)
	if err != nil || !r.Verified {
		t.Fatal(err, r.Semantic.Diagnostics, r.Semantic.Unsupported)
	}
	id, err := w.RootPackageID()
	if err != nil {
		t.Fatal(err)
	}
	exports := []cbackend.CABIExport{{Function: hir.QualifiedModulePath(id, "main::sample"), Symbol: "fairy_sample"}}
	profile := cbackend.Profile{Target: target.Wasm32Emscripten, Dialect: cbackend.DialectC11}
	for _, opts := range []cbackend.CABILibraryOptions{{}, {BrowserF32Bits: true, BrowserCells: true}, {BrowserF32Bits: true, BrowserFrames: true}} {
		if _, err := cbackend.EmitCABILibraryWithOptions(r.MIR, exports, profile, opts); err == nil {
			t.Fatalf("accepted %+v", opts)
		}
	}
	opts := cbackend.CABILibraryOptions{BrowserF32Bits: true}
	lib, err := cbackend.EmitCABILibraryWithOptions(r.MIR, exports, profile, opts)
	if err != nil || !strings.Contains(lib.Header, "uint32_t fairy_sample(uint32_t arg0, uint32_t arg1)") || !strings.Contains(lib.Source, "fy_f32_from_bits(arg1)") || !strings.Contains(lib.Source, "return fy_f32_to_bits(fy_fn_") {
		t.Fatal(err, lib.Header)
	}
	if _, err := cbackend.EmitCABILibraryWithOptions(r.MIR, exports, cbackend.Stage0Profile(), opts); err == nil {
		t.Fatal("native f32 wrapper accepted")
	}
}

func TestBrowserF64Diagnostic(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "export wide(x: f64) -> f64 { return x }\nmain() -> i32 { return 0 }\n")
	args := strings.Fields("experimental build-lib --target wasm32-unknown-emscripten --cc emcc --release --f32-bits --export main::wide=fairy_wide --output build/wide.zip")
	code, _, diag := runForTest(args, root)
	if code != ExitBuildFailure || !strings.Contains(diag, "do not support f64") {
		t.Fatalf("f64 browser export: %d %s", code, diag)
	}
}
