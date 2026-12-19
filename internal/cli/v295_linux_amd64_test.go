package cli

import (
	"fmt"
	"strings"
	"testing"
)

const pick295 = `
@cpu(auto)
pick(data: view []u8) -> u8 { return data[0] }
main() -> i32 {
    assert(pick(b"*") == 42)
    return 42
}
`

func TestV295VariantDispatch(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", pick295)
	for _, tc := range []struct {
		arch, isa, second string
		other             int
	}{
		{"x86_64", "avx2", "avx512f", 1024}, {"aarch64", "sve", "sve2", 128}, {"riscv64", "rvv", "", 0},
	} {
		opts := fmt.Sprintf(` --target %s-linux-gnu --dispatch-map {"$p1::main::pick@%s":3456}`, tc.arch, tc.isa)
		ir := llvmCLI(t, root, "emit --ir"+opts)
		if strings.Count(ir, "icmp uge i64 %extent, 3456") != 1 || !strings.Contains(ir, "@fy_cpu_has_"+tc.isa+"()") {
			t.Fatal(ir)
		}
		if tc.second != "" && (!strings.Contains(ir, fmt.Sprintf("icmp uge i64 %%extent, %d\n", tc.other)) || !strings.Contains(ir, "@fy_cpu_has_"+tc.second+"()")) {
			t.Fatal(ir)
		}
	}
	report := llvmCLI(t, root, `inspect --json --release --optimization-report --dispatch-map {"$p1::main::pick@avx2":4567,"$p1::main::pick@avx512f":6789}`)
	if !strings.Contains(report, `"dispatchThresholds":{"avx2":4567,"avx512f":6789}`) {
		t.Fatal(report)
	}
	for _, bad := range []string{"pick@sve", "pick@", "pick@avx2@avx2", "main@avx2"} {
		if code, _, _ := runForTest([]string{"emit", "--ir", "--dispatch-map", fmt.Sprintf(`{"$p1::main::%s":99}`, bad)}, root); code == 0 {
			t.Fatal(bad)
		}
	}
	opts := `--release --dispatch-map {"$p1::main::pick@avx2":4321}`
	buildV27(t, root, opts)
	if r := buildV27(t, root, strings.Replace(opts, "4321", "5123", 1)); r.IRReused != 1 {
		t.Fatal(r)
	}
}

func TestV295MissingExtent(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", "@cpu(auto)\npick(x: i32) -> i32 { return x }\nmain() -> i32 { return pick(42) }\n")
	if code, _, diag := runForTest([]string{"emit", "--ir", "--dispatch-map", `{"$p1::main::pick@avx2":64}`}, root); code == 0 || !strings.Contains(diag, "no dispatch extent") {
		t.Fatal(code, diag)
	}
}

func TestV295ObservedLoan(t *testing.T) {
	root, _ := llvmProject(t)
	const src = `read(a: view i32) -> i32 { return *a }
main() -> i32 {
    x := 21
    p := view x
    a := *p
    return a + read(p)
}
`
	writeV26(t, root, "src/main.fy", src)
	ir := llvmCLI(t, root, "emit --ir")
	if !strings.Contains(ir, "ptr noalias nonnull align 4 dereferenceable(4) readonly") {
		t.Fatal(ir)
	}
	llvmCLI(t, root, "build --backend native --release")
	runNativeV26(t, root, targetsV25()[0], 42)
	writeV26(t, root, "src/main.fy", strings.NewReplacer("a: view i32", "a: view i32, b: view i32", "return *a", "return *a + *b", "read(p)", "read(p, p)").Replace(src))
	if ir := llvmCLI(t, root, "emit --ir"); strings.Contains(ir, "noalias") {
		t.Fatal(ir)
	}
}
func TestV295TrainingPlan(t *testing.T) {
	root := t.TempDir()
	const good = `{"program":"test","runs":[["train"]],"evaluationRuns":[["test"]],"variantFloors":{"$p1::main::pick@avx2":[256,512]}}`
	for i, plan := range []string{good, strings.Replace(good, `"evaluationRuns":[["test"]],`, "", 1), strings.Replace(good, "train", "test", 1), strings.Replace(good, "avx2", "unknown", 1), strings.Replace(good, "256", "0", 1), strings.Replace(good, "256", "null", 1)} {
		writeV26(t, root, "plan.json", plan)
		if _, _, err := readTrainingPlan(root + "/plan.json"); (err == nil) != (i == 0) {
			t.Fatal(i, err)
		}
	}
}
