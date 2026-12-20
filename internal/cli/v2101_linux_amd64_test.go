package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/llvmbackend"
)

func TestV2101ExplainDispatch(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
@cpu(auto)
pick(i: usize, a: view []i32) -> i32 { return a[i] }
@cpu(auto)
scalar(x: i32) -> i32 { return x }
main() -> i32 {
    a: [2]i32 = [1, 42]
    return scalar(pick(1, view a))
}
`)
	if strings.Contains(llvmCLI(t, root, "inspect --json --optimization-report"), "dispatchExplanation") {
		t.Fatal("unexpected opt-in field")
	}
	for _, tc := range []struct{ arch, features string }{
		{"x86_64", "avx512f avx2"}, {"aarch64", "sve2 sve"}, {"riscv64", "rvv"},
	} {
		opts := " --target " + tc.arch + "-linux-gnu --dispatch-min 2049"
		report := llvmCLI(t, root, "inspect --json --explain-dispatch"+opts)
		var rows []struct {
			Function            string
			DispatchThresholds  map[string]int
			DispatchExplanation *llvmbackend.DispatchDetails
		}
		if err := json.Unmarshal([]byte(report), &rows); err != nil {
			t.Fatal(err)
		}
		ir := llvmCLI(t, root, "emit --ir"+opts)
		seen := 0
		for _, row := range rows {
			p := row.DispatchExplanation
			if strings.HasSuffix(row.Function, "::main") {
				if p != nil {
					t.Fatal(report)
				}
				continue
			}
			if p == nil || p.Fallback != "base" || string(p.Target) != tc.arch+"-linux-gnu" || len(p.Branches) != len(strings.Fields(tc.features)) {
				t.Fatal(report)
			}
			if strings.HasSuffix(row.Function, "::scalar") {
				if p.Extent != "none" || p.Parameter != -1 || p.Branches[0].MinimumElements != 0 || len(p.Branches[0].DecidingFloors) != 0 {
					t.Fatal(p)
				}
				seen++
				continue
			}
			if p.Extent != "view" || p.Parameter != 1 || p.ElementBytes != 4 || strings.Count(ir, "icmp uge i64 %extent, 513") != len(p.Branches) {
				t.Fatal(report, ir)
			}
			for i, name := range strings.Fields(tc.features) {
				v := p.Branches[i]
				if v.Feature != name || v.Probe != "fy_cpu_has_"+name || v.MinimumElements != 513 || row.DispatchThresholds[name] != 2049 || strings.Join(v.DecidingFloors, ",") != "global" {
					t.Fatal(v)
				}
			}
			seen++
		}
		if seen != 2 {
			t.Fatal(report)
		}
	}
	if code, _, _ := runForTest([]string{"emit", "--ir", "--explain-dispatch"}, root); code == 0 {
		t.Fatal("emit accepted inspect option")
	}
}
