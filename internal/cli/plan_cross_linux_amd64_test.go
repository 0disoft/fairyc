package cli

import (
	"encoding/json"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
	"strings"
	"testing"
)

func TestBuildPlanCrossOptions(t *testing.T) {
	root, _ := llvmProject(t)
	for _, args := range []string{
		"--backend c --target riscv64-linux-gnu --cache",
		"--backend c --target riscv64-linux-gnu --locked",
		"--backend c --target aarch64-linux-gnu",
	} {
		for _, cmd := range []string{"build ", "build --plan --json "} {
			if code, out, msg := runForTest(strings.Fields(cmd+args), root); code != ExitInvalidInvocation || out != "" {
				t.Fatal(cmd, args, code, out, msg)
			}
		}
	}
	for _, tc := range []struct{ args, want string }{
		{"--backend c --target riscv64-linux-gnu --release", `"cacheSupported":false`},
		{"--backend c --target riscv64-linux-gnu", "cacheSupported=false"},
		{"--backend native --target riscv64-linux-gnu --cache", `"cacheSupported":true`},
		{"--backend auto --target aarch64-linux-gnu --cache", `"cacheSupported":true`},
		{"--backend c --target x86_64-linux-gnu --cache", `"cacheSupported":true`},
	} {
		cmd := "build --plan " + tc.args
		if strings.HasPrefix(tc.want, "\"") {
			cmd += " --json"
		}
		if s := llvmCLI(t, root, cmd); !strings.Contains(s, tc.want) {
			t.Fatal(cmd, s)
		}
	}
}

func TestBuildPlanStableHostPolicy(t *testing.T) {
	root, _ := llvmProject(t)
	out := llvmCLI(t, root, "build --plan --backend native --target riscv64-linux-gnu --json")
	var plan struct {
		Target           string
		StableHostPolicy cdriver.BuildPolicy
	}
	if err := json.Unmarshal([]byte(out), &plan); err != nil || plan.Target != "riscv64-linux-gnu" || plan.StableHostPolicy != cdriver.StableBuildPolicy(target.X8664LinuxGNU, "gcc") {
		t.Fatalf("%v: %s", err, out)
	}
}
