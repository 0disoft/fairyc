package cli

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestBuildPlanCRuntime(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `use std.io as io
@effects(console)
main() -> i32 {
    discard io.write_stderr("hello")
    return 0
}
`)
	var plan struct {
		Backend string
		Runtime []string
	}
	out := llvmCLI(t, root, "build --plan --backend c --json")
	if err := json.Unmarshal([]byte(out), &plan); err != nil || plan.Backend != "c" || !slices.Contains(plan.Runtime, "linux-console") {
		t.Fatal(out, err)
	}
}
