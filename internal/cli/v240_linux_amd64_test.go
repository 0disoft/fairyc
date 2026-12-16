package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV240Decisions(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `get(a: view []i32, i: usize) -> i32 { return a[i] }
main() -> i32 {
    a: [1]i32 = [42]
    return get(view a, 0)
}
`)
	var rows []struct {
		Function  string
		Decisions []struct {
			Applied bool
			Reason  string
		}
	}
	out := llvmCLI(t, root, "inspect --function get --missed --json")
	if json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || len(rows[0].Decisions) == 0 {
		t.Fatal(out)
	}
	for _, d := range rows[0].Decisions {
		if d.Applied || d.Reason == "" {
			t.Fatal(out)
		}
	}
}
func TestV241GuardedOnly(t *testing.T) {
	root, _ := llvmProject(t)
	out := llvmCLI(t, root, "capabilities --lowering --operation simd.fma --target x86_64-linux-gnu --backend interpreter")
	if !strings.Contains(out, `"path":"guarded-only"`) || !strings.Contains(out, `"interpreter":[]`) {
		t.Fatal(out)
	}
}
func TestV247CrossLTO(t *testing.T) {
	if os.Getenv("FAIRYC_PGO") != "1" {
		return
	}
	root, _ := llvmProject(t)
	for _, arch := range []string{"aarch64", "riscv64"} {
		if arch == "aarch64" && os.Getenv("FAIRYC_ARM64") != "1" || arch == "riscv64" && os.Getenv("FAIRYC_V25_RV64") != "1" {
			continue
		}
		for _, mode := range []string{"thin", "full"} {
			llvmCLI(t, root, "build --backend native --release --target "+arch+"-linux-gnu --lto "+mode)
			runV25(t, 42, "qemu-"+arch, filepath.Join(root, "build", arch+"-linux-gnu", "native-backend"))
		}
	}
}
