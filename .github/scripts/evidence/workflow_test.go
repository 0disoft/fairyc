package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func workflow() string {
	b, e := os.ReadFile("../../workflows/frontend.yml")
	check(e)
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}
func TestRouting(t *testing.T) {
	files, e := filepath.Glob("../../workflows/*.y*ml")
	check(e)
	for _, f := range files {
		data, e := os.ReadFile(f)
		check(e)
		triggers := regexp.MustCompile("(?m)^on:\n((?:  .*\n)+)").FindStringSubmatch(strings.ReplaceAll(string(data), "\r\n", "\n"))[1]
		keys := regexp.MustCompile("(?m)^  [a-zA-Z0-9_-]+:").FindAllString(triggers, -1)
		if len(keys) != 1 || keys[0] != "  workflow_dispatch:" {
			t.Fatal(f, keys)
		}
	}
	_, jobs, _ := strings.Cut(workflow(), "\njobs:\n")
	guards := map[string]string{}
	for _, job := range regexp.MustCompile("(?m)^  ([a-z-]+):$").FindAllStringSubmatch(jobs, -1) {
		guards[job[1]] = regexp.MustCompile("(?m)^  " + job[1] + ":\n(?:    .*\n)*?    if: (.*)$").FindStringSubmatch(jobs)[1]
	}
	full := "(inputs.mode == 'full' || inputs.mode == 'windows-full') && inputs.candidate_sha == ''"
	expected := map[string]string{
		"validate": full, "windows-cli": full, "windows-parser": full,
		"windows-native":   "inputs.mode == 'full' || inputs.mode == 'windows-full' || inputs.candidate_sha != ''",
		"windows-consumer": "(inputs.mode == 'windows-full' || inputs.mode == 'windows-consumer' || inputs.mode == 'full') && inputs.candidate_sha == ''",
		"windows-preview":  "inputs.mode == 'windows-preview' && inputs.candidate_sha == ''",
		"native-c":         "inputs.mode == 'full' && inputs.candidate_sha == ''",
		"host-libraries":   "inputs.mode == 'host-libraries' && inputs.candidate_sha == ''",
	}
	if len(guards) != len(expected) {
		t.Fatal(guards)
	}
	for name, want := range expected {
		if guards[name] != "$"+"{{ "+want+" }}" {
			t.Fatal(name, guards[name])
		}
	}
	if !strings.Contains(strings.Split(jobs, "\n  windows-cli:")[0], "os: ${{ fromJSON(inputs.mode == 'windows-full' && '[\"windows-latest\"]' || '[\"ubuntu-latest\",\"windows-latest\"]') }}") || !strings.Contains(strings.Split(jobs, "\n  native-c:")[1], "needs: [validate, windows-cli, windows-native, windows-parser]") {
		t.Fatal("matrix or dependencies")
	}
}
func diagnostic(s string) string {
	s = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]").ReplaceAllString(s, "")
	s = regexp.MustCompile(`(?m)^[ \t]*(?:[0-9]+[ \t]+)?\|[ \t]?`).ReplaceAllString(s, "")
	return strings.Join(strings.Fields(s), " ")
}
func TestDiagnostic(t *testing.T) {
	if diagnostic("\x1b[31m  6 | differs\x1b[0m\n  | from requested | candidate") != "differs from requested | candidate" {
		t.Fatal("wrapped PowerShell diagnostics")
	}
}
func TestWorkflowPowerShell(t *testing.T) {
	pwsh, e := exec.LookPath("pwsh")
	if e != nil {
		t.Skip("PowerShell 7 required for workflow execution")
	}
	dir := t.TempDir()
	summary := filepath.Join(dir, "summary")
	output := filepath.Join(dir, "output")
	run := func(id, sha, smoke, mixed, want string) string {
		t.Helper()
		_, part, _ := strings.Cut(workflow(), "        id: "+id+"\n")
		_, part, _ = strings.Cut(part, "        run: |\n")
		script := "$ErrorActionPreference = 'Stop'\n"
		for _, l := range strings.Split(part, "\n") {
			if !strings.HasPrefix(l, "          ") {
				break
			}
			script += l[10:] + "\n"
		}
		path := filepath.Join(dir, id+".ps1")
		check(os.WriteFile(path, []byte(script), 0600))
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, pwsh, "-NoProfile", "-NonInteractive", "-File", path)
		cmd.Env = append(os.Environ(), "GITHUB_STEP_SUMMARY="+summary, "GITHUB_OUTPUT="+output, "SOURCE_SHA="+sha, "CANDIDATE_SHA="+sha, "WORKFLOW_SHA="+strings.Repeat("2", 40), "SMOKE_OUTCOME="+smoke, "MIXED_STACK_OUTCOME="+mixed, "GITHUB_RUN_ID=123", "GITHUB_RUN_ATTEMPT=2")
		b, e := cmd.CombinedOutput()
		if (e == nil) != (want == "") || !strings.Contains(diagnostic(string(b)), want) {
			t.Fatalf("%v %s", e, b)
		}
		return string(b)
	}
	sha := strings.Repeat("a", 40)
	run("candidate-input", sha, "", "", "")
	for _, bad := range []string{"main", "refs/tags/v1", "aaaaaaa", strings.ToUpper(sha), strings.Repeat("0", 40), sha + "\n", "$(throw 'input was executed')"} {
		run("candidate-input", bad, "", "", "candidate_sha must be")
	}
	rev, e := exec.Command("git", "rev-parse", "HEAD").Output()
	check(e)
	actual := strings.TrimSpace(string(rev))
	run("revision", actual, "", "", "")
	data, e := os.ReadFile(output)
	check(e)
	if strings.TrimSpace(string(data)) != "source_sha="+actual {
		t.Fatal(string(data))
	}
	check(os.Remove(output))
	run("revision", sha, "", "", "differs from requested candidate")
	if _, e := os.Stat(output); !os.IsNotExist(e) {
		t.Fatal("failed revision published")
	}
	for _, outcome := range []string{"success", "failure", "skipped", "cancelled", ""} {
		for _, p := range [][2]string{{"success", outcome}, {outcome, "success"}} {
			var r struct {
				SourceRevision, RequestedRevision, WorkflowRevision, RunAttempt, Schema, SmokeOutcome, MixedStackOutcome string
				Passed                                                                                                   bool
			}
			check(json.Unmarshal([]byte(run("receipt", sha, p[0], p[1], "")), &r))
			if r.SourceRevision != sha || r.RequestedRevision != sha || r.WorkflowRevision != strings.Repeat("2", 40) || r.RunAttempt != "2" || r.Schema != "fairyc.windows-native-ci/v2" || r.SmokeOutcome != p[0] || r.MixedStackOutcome != p[1] || r.Passed != (outcome == "success") {
				t.Fatal(r)
			}
			b, e := os.ReadFile(summary)
			check(e)
			if !strings.Contains(string(b), sha) {
				t.Fatal("missing summary")
			}
		}
	}
}
