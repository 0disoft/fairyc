package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func llvmProject(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var source string
	for _, file := range []string{"fairy.toml", "src/main.fy"} {
		data, err := os.ReadFile(filepath.Join("../../examples/native_backend", file))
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
		source = string(data)
	}
	return root, source
}
func llvmCLI(t *testing.T, root, cmd string) string {
	t.Helper()
	code, out, diag := runForTest(strings.Fields(cmd), root)
	if code != 0 {
		t.Fatalf("%s: %d %s", cmd, code, diag)
	}
	return out
}
func llvmStatus(t *testing.T, path string, want int) {
	t.Helper()
	c := exec.Command(path)
	output, err := c.CombinedOutput()
	if c.ProcessState == nil || c.ProcessState.ExitCode() != want {
		t.Fatalf("want exit %d, got %v %s", want, err, output)
	}
}
func TestV24Native(t *testing.T) {
	root, src := llvmProject(t)
	llvmCLI(t, root, "lock")
	for cmd, expected := range map[string]string{
		"emit --ir --locked":                            "@llvm.sadd.with.overflow.i32",
		"emit --mir":                                    "struct-construct",
		"emit --asm --release":                          "main:",
		"emit --ir --target riscv64-linux-gnu":          "riscv64-linux-gnu",
		"inspect main.fy --function step --allocations": "stackBytes",
		"inspect --vectorization":                       "vectorInstructions",
	} {
		if !strings.Contains(llvmCLI(t, root, cmd), expected) {
			t.Errorf("%s missing %q", cmd, expected)
		}
	}
	for _, bad := range []string{"emit", "emit --ir --asm", "build --backend typo", "build --cpu native --target riscv64-linux-gnu", "inspect --function absent", "emit --ir --cache"} {
		if code, _, _ := runForTest(strings.Fields(bad), root); code != ExitInvalidInvocation {
			t.Errorf("%s: %d", bad, code)
		}
	}
	for i, want := range []string{"compiled 3, reused 0", "compiled 0, reused 3", "compiled 1, reused 2"} {
		status := 42
		if i == 2 {
			changed := strings.Replace(src, "fib(8) * 2", "fib(8) * 3", 1)
			if err := os.WriteFile(filepath.Join(root, "src/main.fy"), []byte(changed), 0600); err != nil {
				t.Fatal(err)
			}
			status = 63
		}
		out := llvmCLI(t, root, "build --backend native --release --cache")
		if !strings.Contains(out, want) {
			t.Fatalf("expected %s, got %s", want, out)
		}
		llvmStatus(t, filepath.Join(root, "build/native-backend"), status)
	}
}
func TestV24Differential(t *testing.T) {
	root, src := llvmProject(t)
	for _, tc := range []struct {
		src  string
		want int
	}{
		{src, 42},
		{"f(x: i32) -> i32 { return x + 1 }\nmain() -> i32 { return f(2147483647) }", 130},
		{"f(x: i32) -> i32 { return 42 / x }\nmain() -> i32 { return f(0) }", 131},
		{"f(x: i32) -> i32 { return x / -1 }\nmain() -> i32 { return f(-2147483648) }", 132},
		{"main() { assert(false) }", 134},
		{"main() -> i32 {\n    a := simd.splat_i32x8(21)\n    return simd.extract(simd.add(a, a), 7)\n}", 42},
		{"at(i: usize) -> i32 {\n    data: [2]i32 = [1, 2]\n    return data[i]\n}\nmain() -> i32 { return at(2) }", 129},
		{`main() -> i32 {
    var x: i32 = 42
    unsafe {
        asm x86_64 {
            "not {x}"
            "not {x}"
            inout x
        }
    }
    return x
}`, 42},
	} {
		if err := os.WriteFile(filepath.Join(root, "src/main.fy"), []byte(tc.src+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, backend := range []string{"c", "native"} {
			llvmCLI(t, root, "build --backend "+backend+" --release")
			llvmStatus(t, filepath.Join(root, "build/native-backend"), tc.want)
		}
	}
}
func TestV24PairABI(t *testing.T) {
	root, _ := llvmProject(t)
	var rows []struct {
		Symbol    string
		CodeBytes uint64
	}
	if err := json.Unmarshal([]byte(llvmCLI(t, root, "inspect --function step --release")), &rows); err != nil || len(rows) != 1 || rows[0].CodeBytes == 0 {
		t.Fatalf("inspection: %v %+v", err, rows)
	}
	harness := fmt.Sprintf(`#include <stdint.h>
typedef struct { int32_t x, y; } Pair;
extern Pair step(Pair) __asm__("%s");
int __wrap_main(void) {
 Pair p = step((Pair){-37,79});
 if (p.x != 79 || p.y != 42) return 1;
 p = step((Pair){-1,-2147483647});
 return p.x != -2147483647 || p.y != INT32_MIN;
}`, rows[0].Symbol)
	for name, data := range map[string]string{"unit.ll": llvmCLI(t, root, "emit --ir"), "abi.c": harness} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range [][]string{{"clang", "-O3", "-c", "unit.ll", "-o", "unit.o"}, {"gcc", "-O3", "abi.c", "unit.o", "-Wl,--wrap=main", "-o", "abi"}} {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = root
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, data)
		}
	}
	llvmStatus(t, filepath.Join(root, "abi"), 0)
}

func TestV24Freestanding(t *testing.T) {
	root, _ := llvmProject(t)
	src := `main() -> i32 {
    when target.os == none {
        a := 45
        b := 3
        var result := 0
        unsafe {
            asm riscv64 {
                "sub {result}, {a}, {b}"
                in a
                in b
                out result
            }
        }
        return result
    } else {
        return 0
    }
}
`
	if err := os.WriteFile(filepath.Join(root, "src/main.fy"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	ir := llvmCLI(t, root, "emit --ir --target riscv64-none-elf")
	if !strings.Contains(ir, "subw") || strings.Contains(ir, "_Exit") {
		t.Fatal(ir)
	}
	for range 2 {
		llvmCLI(t, root, "build --target riscv64-none-elf --release")
	}
	path := filepath.Join(root, "build/riscv64-none-elf/native-backend.o")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("object %v %v", info, err)
	}
}
