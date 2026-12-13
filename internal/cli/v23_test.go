package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV23Hardware(t *testing.T) {
	root := t.TempDir()
	var original string
	for _, file := range []string{"fairy.toml", "src/main.fy", "tests/main.fy"} {
		data, err := os.ReadFile(filepath.Join("../../examples/hardware", file))
		if err != nil {
			t.Fatal(err)
		}
		if file == "src/main.fy" {
			original = string(data)
		}
		dest := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, cmd := range []string{"lock", "check --locked", "check --locked --cache", "fmt --check --workspace", "test --exact tests::main::vectors", "experimental emit-workspace-c --target x86_64-linux-gnu", "experimental emit-workspace-c --target riscv64-linux-gnu"} {
		code, out, diag := runForTest(strings.Fields(cmd), root)
		if code != 0 {
			t.Fatalf("%s: %d %s", cmd, code, diag)
		}
		if strings.HasPrefix(cmd, "experimental") {
			for _, token := range []string{"__atomic_store_n(", "__ATOMIC_RELEASE", "__atomic_compare_exchange_n(", "__ATOMIC_ACQUIRE", "__builtin_cpu_supports", "__riscv_vsetvl_e8m1", "pthread_join", "fy_simd256"} {
				if !strings.Contains(out, token) {
					t.Errorf("missing %s", token)
				}
			}
		}
	}
	for _, tc := range []struct{ old, new, diag string }{
		{"if cpu.has(avx2)", "if cpu.has(rvv)", "matching if cpu.has"},
		{"if cpu.has(avx2)", "if true", "matching if cpu.has"},
		{"cpu.has(rvv)", "cpu.has(other)", "unsupported hardware operation"},
		{"40, release", "40, acquire", "invalid atomic operation or memory order"},
		{"load(p, acquire)", "load(p, release)", "invalid atomic operation or memory order"},
		{"seq_cst, acquire", "release, acquire", "invalid atomic operation or memory order"},
		{"var value: u32", "var value: i32", "E1006"},
		{"main() {", "main() {\n    atomic.fence(seq_cst)", "E5101"},
		{"vec[8, u32]", "vec[7, u32]", "E0008"},
		{"thread.sum(view data)", "thread.sum(edit data)", "E1006"},
	} {
		src := strings.Replace(original, tc.old, tc.new, 1)
		if src == original {
			t.Fatal(tc.old)
		}
		if tc.new == "var value: i32" {
			src = strings.Replace(src, "as *u32", "as *i32", 1)
		}
		if strings.Contains(tc.new, "edit data") {
			src = strings.Replace(src, "data: [5]", "var data: [5]", 1)
		}
		if err := os.WriteFile(filepath.Join(root, "src/main.fy"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		if code, _, diag := runForTest([]string{"check"}, root); code == 0 || !strings.Contains(diag, tc.diag) {
			t.Errorf("%s: want %q got %d %s", tc.new, tc.diag, code, diag)
		}
	}
}
