package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExplainBuildCache(t *testing.T) {
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	args := []string{"build", "--locked", "--cache", "--json", "--explain-cache"}
	for _, bad := range [][]string{append(args, "--timings"), append(args, "--explain-cache"), {"run", "--explain-cache"}} {
		if code, _, _ := runForTest(bad, root); code != ExitInvalidInvocation {
			t.Fatal(bad)
		}
	}
	build := func() (cacheExplanation, string) {
		t.Helper()
		code, out, diag := runForTest(args, root)
		var r cacheExplanation
		if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || r.Schema != "fairyc.cache-explanation/v1" || strings.Contains(diag, root) || !json.Valid([]byte(out)) {
			t.Fatalf("%d %s %s", code, out, diag)
		}
		return r, out
	}
	prepareNativeProfile(t, root)
	cold, receipt := build()
	if cold.Packages == nil || cold.Packages.Stored != 2 || (cold.Calls["compile"] == 0 && cold.Objects["partition"]["hit"] == 0) || cold.Calls["link"] == 0 {
		t.Fatal(cold)
	}
	warm, next := build()
	if cold.Image == "no_record" && (warm.Image != "hit" || warm.MIR != "skipped_image_hit" || len(warm.Calls) != 0 || next != receipt) {
		t.Fatal(warm)
	}
	writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", "module answer; pub fn i32 value(){return 45;}")
	code, out, diag := runForTest(args, root)
	if code != ExitPackageFailure || out != "" || !strings.Contains(diag, `"failed_stage":"prepare"`) {
		t.Fatalf("%d %s %s", code, out, diag)
	}
	prepareNativeProfile(t, root)
	edit, _ := build()
	if edit.MIR != "partial-hit" || edit.Packages == nil || edit.Packages.Hits != 1 || edit.Packages.Misses != 1 {
		t.Fatal(edit)
	}
	t.Setenv("CPATH", root)
	bypass, _ := build()
	if bypass.ToolchainIssue == nil || bypass.ToolchainIssue.Code != "gcc_environment" || !strings.Contains(bypass.ToolchainIssue.Suggestion, "CPATH") {
		t.Fatal(bypass.ToolchainIssue)
	}
	doctor := workspaceDoctorReport(t, root, 0)
	if doctor.ToolchainIssue == nil || *doctor.ToolchainIssue != *bypass.ToolchainIssue {
		t.Fatal(doctor.ToolchainIssue)
	}
	code, text, diag := runForTest([]string{"doctor", "--workspace"}, root)
	if code != 0 || diag != "" || !strings.Contains(text, "gcc_environment") || strings.Contains(text, root) {
		t.Fatal(code, text, diag)
	}
	if bypass.Reason != "toolchain_bypass" || bypass.MIR != "all-hit" {
		t.Fatal(bypass)
	}
}
