package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV233Bind(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "demo.h", "int twice(int x); void consume(void *p);")
	code, out, diag := runForTest([]string{"bind", "demo.h"}, root)
	if code != 0 || out != "extern C twice(arg0: i32) -> i32\n" || !strings.Contains(diag, "consume") {
		t.Fatal(code, out, diag)
	}
	if code, _, _ := runForTest([]string{"bind", "demo.h", "--output", "src/main.fy"}, root); code == 0 {
		t.Fatal("overwritten")
	}
}
func TestV233ARM(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
@layout(C)
struct Pair {
    x: f64
    y: f64
}
extern C flip(p: Pair) -> Pair
main() -> i32 {
    p := Pair { x: 1.0, y: 2.0 }
    unsafe {
        r := flip(p)
        assert(r.x == 2.0)
    }
    return 42
}
`)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["bridge.c"]}`)
	writeV26(t, root, "bridge.c", `typedef struct {double x,y;} Pair; Pair flip(Pair a){return (Pair){a.y,a.x};}`)
	if !strings.Contains(llvmCLI(t, root, "emit --ir --target aarch64-linux-gnu"), "[2 x double]") {
		t.Fatal("HFA transport")
	}
	if os.Getenv("FAIRYC_ARM64") == "1" {
		for _, sample := range []string{"", "native_ffi"} {
			if sample != "" {
				for _, path := range []string{"src/main.fy", "bridge.c", "fairy.linux.json"} {
					data, err := os.ReadFile(filepath.Join("../../examples", sample, path))
					if err != nil {
						t.Fatal(err)
					}
					writeV26(t, root, path, string(data))
				}
			}
			llvmCLI(t, root, "build --backend native --release --target aarch64-linux-gnu")
			want := 42
			if sample != "" {
				want = 0
			}
			runV25(t, want, "qemu-aarch64", filepath.Join(root, "build/aarch64-linux-gnu/native-backend"))
		}
	}
}
