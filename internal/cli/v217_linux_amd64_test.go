package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

const proofSourceV217 = `update(a: view i32, b: edit i32) {
    *b = *a + *a
}
main() -> i32 {
    a: [4]i32 = [1, 2, 3, 4]
    var i: usize = 0
    var s := 0
    for i < a.len {
        s += a[i] + a[i]
        i += 1
    }
    var r := 0
    update(view s, edit r)
    return r
}
`

func TestV217Proofs(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", proofSourceV217)
	ir := llvmCLI(t, root, "emit --ir")
	if strings.Count(ir, "ptr noalias nonnull align 4 dereferenceable(4)") != 2 || !strings.Contains(ir, "ptr readonly %a0, ptr writeonly %a1") || strings.Count(ir, "icmp ult i64") != 1 || strings.Contains(ir, "load [4 x i32]") {
		t.Fatal(ir)
	}
	out := llvmCLI(t, root, "inspect --bounds --cost")
	var rows []struct {
		Function                                                                                    string
		BoundsChecks, ProvenBoundsChecks, PromotedLocals, ExclusiveLoanArguments, ReusedBorrowLoads int
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 2 {
		t.Fatal(out, err)
	}
	for _, r := range rows {
		if strings.HasSuffix(r.Function, "::main") {
			if r.BoundsChecks != 2 || r.ProvenBoundsChecks != 2 || r.PromotedLocals == 0 || r.ExclusiveLoanArguments != 2 {
				t.Fatal(r)
			}
		} else if r.ReusedBorrowLoads != 1 {
			t.Fatal(r)
		}
	}
	for _, id := range targetsV25() {
		opts := "--release --target " + string(id)
		writeV26(t, root, "src/main.fy", proofSourceV217)
		buildV27(t, root, opts)
		runNativeV26(t, root, id, 40)
		// The caller's MIR is unchanged, but the callee now reads and writes b.
		writeV26(t, root, "src/main.fy", strings.Replace(proofSourceV217, "*a + *a", "*a + *b", 1))
		if change := buildV27(t, root, opts); change.IRReused != 0 {
			t.Fatal(change)
		}
		runNativeV26(t, root, id, 20)
		if text := llvmCLI(t, root, "emit --ir"); strings.Contains(text, "writeonly") || strings.Count(text, "noalias") != 1 {
			t.Fatal(text)
		}
	}
}

func TestV217RangeBarriers(t *testing.T) {
	const code = `at(n: usize) -> i32 {
    a: [2]i32 = [5, 9]
    var i := n
    if i < a.len {
        CHANGE
        return a[i]
    }
    return 0
}
main() -> i32 { return at(1) }
`
	for _, change := range []string{"i = 2", "if n == 1 { i = 2 }", "bump(edit i)"} {
		src := strings.Replace(code, "CHANGE", change, 1)
		if change == "bump(edit i)" {
			src += "bump(i: edit usize) { *i = 2 }\n"
		}
		root, _ := llvmProject(t)
		writeV26(t, root, "src/main.fy", src)
		if text := llvmCLI(t, root, "inspect --function at --bounds"); !strings.Contains(text, `"provenBoundsChecks":0`) {
			t.Fatal(text)
		}
		for _, id := range targetsV25() {
			llvmCLI(t, root, "build --backend native --release --target "+string(id))
			runNativeV26(t, root, id, 129)
		}
	}
}

func TestV217Cleanup(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `extern C record(id: i32)
extern C events() -> i32
resource Trace {
    id: i32
    drop { unsafe { record(self.id) } }
}
work(early: bool) {
    a := Trace { id: 1 }
    b := move a
    if early { return }
    c := Trace { id: 2 }
}
main() -> i32 {
    work(true)
    work(false)
    return unsafe { events() }
}
`)
	writeV26(t, root, "bridge.c", "static int n; void record(int i){ n=n*10+i; } int events(void){return n;}\n")
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["bridge.c"]}`)
	if text := llvmCLI(t, root, "inspect --function work --cost"); !strings.Contains(text, `"directDrops":3`) {
		t.Fatal(text)
	}
	for _, id := range targetsV25() {
		if id == target.RISCV64LinuxGNU {
			// The RV64 C build command does not link fairy.linux.json companions.
			// Compile the target's emitted C with the same event recorder explicitly.
			writeV26(t, root, "unit.c", llvmCLI(t, root, "experimental emit-workspace-c --target "+string(id)))
			exe := filepath.Join(root, "trace")
			runV25(t, 0, "riscv64-linux-gnu-gcc", "-std=c11", "-static", "-O3", "-march=rv64gc", "-mabi=lp64d", filepath.Join(root, "unit.c"), filepath.Join(root, "bridge.c"), "-o", exe)
			runV25(t, 121, "qemu-riscv64", "-cpu", "rv64,v=false", exe)
		} else {
			llvmCLI(t, root, "build --backend c --release --target "+string(id))
			runNativeV26(t, root, id, 121)
		}
		llvmCLI(t, root, "build --backend native --release --target "+string(id))
		runNativeV26(t, root, id, 121)
	}
}
