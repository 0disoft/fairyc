package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func cellFixture(t *testing.T) string {
	t.Helper()
	root := boundaryProject(t, "v3")
	data, err := os.ReadFile("../../examples/brownie_cells/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	putBoundary(t, root, string(data))
	return root
}

func TestV311CellLink(t *testing.T) {
	w, err := workspaceloader.Load(cellFixture(t))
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
	var exports []cbackend.CABIExport
	for _, name := range []string{"low", "high", "join", "add_bits", "echo"} {
		exports = append(exports, cbackend.CABIExport{Function: hir.QualifiedModulePath(id, "main::"+name), Symbol: "fairy_" + name})
	}
	profile := cbackend.Profile{Target: target.Wasm32Emscripten, Dialect: cbackend.DialectC11}
	if _, err := cbackend.EmitCABILibrary(r.MIR, exports, profile); err == nil || !strings.Contains(err.Error(), "extern bc5_") {
		t.Fatal(err)
	}
	lib, err := cbackend.EmitCABILibraryWithOptions(r.MIR, exports, profile, cbackend.CABILibraryOptions{BrowserCells: true})
	if err != nil || !lib.Browser.Options.BrowserCells || lib.Browser.Options.BrowserFrames || len(lib.ExportedSymbols) != 5 || strings.Contains(lib.Header, "bc5_") {
		t.Fatal(err, lib.Header)
	}
	for _, name := range []string{"bc5_cell_low", "bc5_cell_high", "bc5_cell_from_words", "bc5_add"} {
		if !strings.Contains(lib.Source, name+"(") {
			t.Fatal(name)
		}
	}
}

func TestV311CellRestrictions(t *testing.T) {
	root := boundaryProject(t, "v3")
	t.Setenv("PATH", t.TempDir())
	flags := "experimental build-lib --target wasm32-unknown-emscripten --cc emcc --abi5-cells --export main::cell=fairy_cell --output build/cell.zip"
	for _, tc := range []struct{ name, typ string }{
		{"bc5_add", "i64"}, {"bc5_add", "i32"}, {"bc5_mul", "i64"}, {"other", "i64"},
	} {
		putBoundary(t, root, strings.NewReplacer("NAME", tc.name, "TYPE", tc.typ).Replace(`extern C NAME(a: TYPE, b: TYPE) -> TYPE
export cell(a: TYPE, b: TYPE) -> TYPE { return unsafe { NAME(a, b) } }
`))
		want := "extern " + tc.name
		if tc.name == "bc5_add" && tc.typ == "i64" {
			want = "require emcc"
		}
		if code, out, msg := runForTest(strings.Fields(flags), root); code != ExitBuildFailure || out != "" || !strings.Contains(msg, want) {
			t.Fatal(tc, code, out, msg)
		}
	}
	for _, extra := range []string{" --frame-buffer", " --abi-records"} {
		if code, _, _ := runForTest(strings.Fields(flags+extra), root); code != ExitInvalidInvocation {
			t.Fatal(extra, code)
		}
	}
}
