package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestV323BrowserBindingPlan(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "export echo(x: i64) -> i64 { return x }\n")
	t.Setenv("PATH", t.TempDir())
	const flags = " --bindings --export main::echo=fairy_echo"
	code, out, msg := runForTest(strings.Fields(browserPlanCommand+flags), root)
	var plan cdriver.BrowserPlan
	if code != ExitSuccess || msg != "" || json.Unmarshal([]byte(out), &plan) != nil ||
		!slices.Equal(plan.Files, []string{"fairyc_exports.h", "fairyc.wasm", "exports.c", "fairyc.mjs", "build.json", "bindings.json", "fairyc.d.ts", "fairyc.d.mts"}) {
		t.Fatal(code, out, msg)
	}
	for _, cmd := range []string{"build-lib --output build/a.zip", "experimental build-lib --plan --target aarch64-linux-gnu --cc gcc", browserPlanCommand + "--bindings"} {
		if code, out, msg := runForTest(strings.Fields(cmd+flags), root); code != ExitInvalidInvocation || out != "" || !strings.Contains(msg, "--bindings") {
			t.Error(cmd, code, out, msg)
		}
	}
}
