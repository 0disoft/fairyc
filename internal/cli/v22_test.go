package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV22Specialization(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"fairy.toml", "src/main.fy", "tests/main.fy"} {
		data, err := os.ReadFile(filepath.Join("../../examples/compile_time", file))
		if err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, cmd := range []string{"lock", "check --locked", "fmt --check --workspace", "test --locked"} {
		if code, out, diag := runForTest(strings.Fields(cmd), root); code != 0 || cmd == "test --locked" && !strings.Contains(out, "2 passed") {
			t.Fatalf("%s: %d %s %s", cmd, code, out, diag)
		}
	}
	for _, tc := range []struct{ src, diag string }{
		{"static_assert(false)", "E4305"},
		{"const N: usize = 18446744073709551615 + 1", "E4303"},
		{"const N: usize = 4294967296 * 4294967296", "E4303"},
		{"static_assert(offset_of(i32, missing) == 0)", "E4302"},
		{"const recurse(n: usize) -> usize { return recurse(n) }\nconst N: usize = recurse(1)", "E4304"},
		{"const bad(x: usize) -> usize {\n    var y := x\n    return y\n}", "E4301"},
	} {
		if err := os.WriteFile(filepath.Join(root, "src/main.fy"), []byte(tc.src+"\nmain() {}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if code, _, diag := runForTest([]string{"check"}, root); code == 0 || !strings.Contains(diag, tc.diag) {
			t.Errorf("%s: want %s got %d %s", tc.src, tc.diag, code, diag)
		}
	}
}
