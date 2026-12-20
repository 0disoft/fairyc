package workspacecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func integerWorkspace(t *testing.T, src string) workspaceloader.Workspace {
	t.Helper()
	root := t.TempDir()
	data, err := os.ReadFile("../../spec/fixtures/layout/wasm32/fairy.toml")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "fairy.toml"), string(data))
	if err := os.MkdirAll(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "src/main.fy"), src)
	return loadCacheWorkspace(t, root)
}

func TestBrowserIntegerExecution(t *testing.T) {
	for _, tc := range []struct{ expr, args, want, trap string }{
		{"x << y", "1, 31", "2147483648", ""},
		{"x << y", "1, 32", "0", "invalid-shift"},
		{"x >> y", "0xffffffff, 32", "0", "invalid-shift"},
		{"x << y", "2, 31", "0", "integer-overflow"},
		{"x + y", "0xffffffff, 1", "0", "integer-overflow"},
		{"x * y", "1073741823, 4", "4294967292", ""},
		{"x * y", "1073741824, 4", "0", "integer-overflow"},
		{"~x", "0, 0", "0xffffffff", ""},
	} {
		t.Run(tc.expr+tc.args, func(t *testing.T) {
			w := integerWorkspace(t, fmt.Sprintf(`calc(x: usize, y: usize) -> usize { return %s }
main() -> i32 {
    if calc(%s) == %s { return 1 }
    return 0
}
`, tc.expr, tc.args, tc.want))
			r, err := CheckForTarget(w, target.Wasm32Emscripten)
			if err != nil || !r.Verified || r.MIR.USize().Bits != 32 {
				t.Fatal(err, r.Semantic.Diagnostics, r.Semantic.Unsupported, r.MIR.USize())
			}
			root, err := w.RootPackageID()
			if err != nil {
				t.Fatal(err)
			}
			out, err := interpreter.Execute(r.MIR, hir.QualifiedModulePath(root, "main")+"::main")
			if err != nil || out.TrapCategory != tc.trap || tc.trap != "" && out.Kind != interpreter.OutcomeTrap || tc.trap == "" && (out.Kind != interpreter.OutcomeReturn || out.Value != 1) {
				t.Fatal(out, err)
			}
		})
	}
}

func TestBrowserCacheIsolation(t *testing.T) {
	w := integerWorkspace(t, `const N: usize = ~0
main() -> i32 {
    if N == 0xffffffff { return 1 }
    return 0
}
`)
	cfg := persistentTestConfiguration(t.TempDir(), "width-test")
	for i, id := range []target.ID{target.X8664LinuxGNU, target.Wasm32Emscripten, target.Wasm32Emscripten, target.X8664LinuxGNU} {
		cfg.Target = id
		s, err := NewSourceSession(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.Check(w)
		if closeErr := s.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil || !r.Compiler.Verified || r.Compiler.MIR.USize() != target.USize(id) || (i < 2 && (r.Cache.Hits != 0 || r.Cache.Stored == 0)) || (i >= 2 && r.Cache.Hits == 0) {
			t.Fatal(i, err, r.Cache, r.Compiler.Semantic.Diagnostics, r.Compiler.Semantic.Unsupported, r.Compiler.MIR.USize())
		}
		var want int32
		if id == target.Wasm32Emscripten {
			want = 1
		}
		assertWorkspaceResult(t, w, r.Compiler, want)
	}
}
