package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestV38BrowserLibraryEmission(t *testing.T) {
	root := boundaryProject(t, "v3")
	data, err := os.ReadFile("../../examples/browser_scalar/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	putBoundary(t, root, string(data)+"\nunused() -> i32 { return 12345 }\n")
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
	exports := []cbackend.CABIExport{{Function: hir.QualifiedModulePath(id, "main::version"), Symbol: "fairy_version"}, {Function: hir.QualifiedModulePath(id, "main::add"), Symbol: "fairy_add"}}
	lib, err := cbackend.EmitCABILibrary(r.MIR, exports, cbackend.Profile{Target: target.Wasm32Emscripten, Dialect: cbackend.DialectC11})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(lib.ExportedSymbols, ",") != "fairy_add,fairy_version" || strings.Contains(lib.Source, "main(") || strings.Contains(lib.Source, "12345") || !strings.Contains(lib.Source, "__builtin_trap()") {
		t.Fatal(lib.Source)
	}
}

func TestV38BrowserLibraryRejections(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "export version() -> i32 { return 1 }\nsize() -> usize { return 1 }\n")
	t.Setenv("PATH", t.TempDir())
	base := "experimental build-lib --target wasm32-unknown-emscripten --output build/browser.zip "
	for _, tc := range []struct {
		flags string
		code  int
		msg   string
	}{
		{"--cc gcc --export main::version=fairy_v", ExitInvalidInvocation, "emcc"},
		{"--cc emcc --abi-records --export main::version=fairy_v", ExitInvalidInvocation, "scalar"},
		{"--cc emcc --export main::size=fairy_size", ExitBuildFailure, "fixed-width"},
		{"--cc emcc --export main::version=main", ExitBuildFailure, "symbol"},
		{"--cc emcc --export main::version=fairy_v", ExitBuildFailure, "emcc 3.1.69"},
	} {
		code, out, msg := runForTest(strings.Fields(base+tc.flags), root)
		if code != tc.code || out != "" || !strings.Contains(msg, tc.msg) {
			t.Errorf("%s: %d %s %s", tc.flags, code, out, msg)
		}
		if _, err := os.Stat(filepath.Join(root, "build/browser.zip")); !os.IsNotExist(err) {
			t.Fatal("published failed build", err)
		}
	}
}

func TestV38BrowserLibraryTransitiveForeignCall(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, `extern C system(code: i32) -> i32
helper(x: i32) -> i32 { return unsafe { system(x) } }
wrapper(x: i32) -> i32 { return helper(x) }
`)
	args := strings.Fields("experimental build-lib --target wasm32-unknown-emscripten --cc emcc --export main::wrapper=fairy_wrapper --output build/denied.zip")
	code, out, msg := runForTest(args, root)
	if code != ExitBuildFailure || out != "" || !strings.Contains(msg, "main::wrapper -> $p1::main::helper -> extern system") {
		t.Fatal(code, out, msg)
	}
}
