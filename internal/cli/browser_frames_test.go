package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestV39FrameExports(t *testing.T) {
	root := boundaryProject(t, "v3")
	data, err := os.ReadFile("../../examples/browser_frames/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	putBoundary(t, root, string(data))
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
	exports := []cbackend.CABIExport{{Function: hir.QualifiedModulePath(id, "main::step"), Symbol: "fairy_step"}}
	profile := cbackend.Profile{Target: target.Wasm32Emscripten, Dialect: cbackend.DialectC11}
	for _, frames := range []bool{false, true} {
		lib, err := cbackend.EmitCABILibraryWithOptions(r.MIR, exports, profile, cbackend.CABILibraryOptions{BrowserFrames: frames})
		if err != nil {
			t.Fatal(err)
		}
		if lib.Browser.Options.BrowserFrames != frames || !slices.Contains(lib.ExportedSymbols, "fairy_step") {
			t.Fatal(lib.ExportedSymbols)
		}
		for _, name := range []string{"version", "capacity", "init", "offset", "bytes", "generation", "tick", "shutdown"} {
			symbol := "fairy_frame_" + name
			if slices.Contains(lib.ExportedSymbols, symbol) != frames || strings.Contains(lib.Header, symbol+"(") != frames || strings.Contains(lib.Source, symbol+"(") != frames {
				t.Fatal(symbol, frames)
			}
		}
	}
}

func TestV39FrameRejections(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "export step(a: i32, b: i32) -> i32 { return a + b }\nother() -> i32 { return 1 }\n")
	t.Setenv("PATH", t.TempDir())
	base := "experimental build-lib --frame-buffer --output build/frames.zip --target "
	for _, tc := range []struct {
		targetFlags string
		code        int
		want        string
	}{
		{"aarch64-linux-gnu --cc gcc --export main::step=fairy_step", ExitInvalidInvocation, "requires wasm32"},
		{"wasm32-unknown-emscripten --cc emcc --export main::step=fairy_other", ExitBuildFailure, "named fairy_step"},
		{"wasm32-unknown-emscripten --cc emcc --export main::step=fairy_step --export main::other=fairy_other", ExitBuildFailure, "one wasm32 export"},
		{"wasm32-unknown-emscripten --cc emcc --export main::other=fairy_step", ExitBuildFailure, "(i32, i32) -> i32"},
		{"wasm32-unknown-emscripten --cc emcc --export main::step=fairy_step", ExitBuildFailure, "require emcc"},
	} {
		code, out, msg := runForTest(strings.Fields(base+tc.targetFlags), root)
		if code != tc.code || out != "" || !strings.Contains(msg, tc.want) {
			t.Error(tc.targetFlags, code, out, msg)
		}
		if _, err := os.Stat(filepath.Join(root, "build/frames.zip")); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}
