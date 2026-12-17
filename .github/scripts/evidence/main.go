package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/0disoft/fairyc/internal/mixedstack"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func collect(raw []byte, env func(string) string, revision string) map[string]any {
	report := map[string]any{"schema": "fairyc.windows-mixed-stack-ci/v1", "passed": false, "errors": []string{}, "evidenceSHA256": fmt.Sprintf("%x", sha256.Sum256(raw))}
	for key, name := range map[string]string{"sourceRevision": "SOURCE_SHA", "requestedRevision": "CANDIDATE_SHA", "workflowRevision": "WORKFLOW_SHA", "runId": "GITHUB_RUN_ID", "runAttempt": "GITHUB_RUN_ATTEMPT", "smokeOutcome": "SMOKE_OUTCOME"} {
		report[key] = env(name)
	}
	fail := func(msg string) map[string]any { report["errors"] = []string{msg}; return report }
	sha := regexp.MustCompile("^[a-f0-9]{40}$")
	id := regexp.MustCompile("^[1-9][0-9]*$")
	zero := strings.Repeat("0", 40)
	if !sha.MatchString(revision) || revision == zero || report["sourceRevision"] != revision {
		return fail("checked-out source revision mismatch")
	}
	if report["requestedRevision"] != "" && report["requestedRevision"] != revision {
		return fail("requested candidate revision mismatch")
	}
	if !sha.MatchString(env("WORKFLOW_SHA")) || report["workflowRevision"] == zero {
		return fail("missing workflow revision")
	}
	if !id.MatchString(env("GITHUB_RUN_ID")) || !id.MatchString(env("GITHUB_RUN_ATTEMPT")) {
		return fail("missing hosted run identity")
	}
	if report["smokeOutcome"] != "success" {
		return fail("native smoke did not succeed")
	}
	var p struct {
		Schema, SourceRevision string
		Passed                 bool
		Rows                   []json.RawMessage
	}
	if json.Unmarshal(raw, &p) != nil || p.Schema != "fairyc.windows-mixed-stack/v1" || !p.Passed || p.SourceRevision != revision {
		return fail("invalid native receipt")
	}
	var rows []mixedstack.Observation
	for _, data := range p.Rows {
		var row mixedstack.Observation
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &row) != nil || json.Unmarshal(data, &fields) != nil {
			return fail("invalid observation")
		}
		for _, k := range []string{"trapCategory", "trapCode", "trapControlHex"} {
			if fields[k] == nil || bytes.Equal(fields[k], []byte("null")) {
				return fail("missing " + k)
			}
		}
		var trace []struct{ Values []*int64 }
		if json.Unmarshal(fields["trace"], &trace) != nil {
			return fail("invalid trace")
		}
		for _, event := range trace {
			for _, v := range event.Values {
				if v == nil {
					return fail("invalid trace value")
				}
			}
		}
		rows = append(rows, row)
	}
	if err := mixedstack.ValidateMatrix(rows); err != nil {
		return fail(err.Error())
	}
	report["passed"] = true
	report["rows"] = p.Rows
	return report
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func windows(path string) bool {
	raw, _ := os.ReadFile(path)
	rev, e := exec.Command("git", "rev-parse", "--verify", "HEAD").Output()
	check(e)
	report := collect(raw, os.Getenv, strings.TrimSpace(string(rev)))
	check(json.NewEncoder(os.Stdout).Encode(report))
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		rows, _ := report["rows"].([]json.RawMessage)
		delete(report, "rows")
		report["executions"] = len(rows)
		data, e := json.MarshalIndent(report, "", "  ")
		check(e)
		f, e := os.OpenFile(summary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		check(e)
		_, e = fmt.Fprintf(f, "\n### Same-commit Fairy/C mixed stack\n\n~~~json\n%s\n~~~\n", data)
		check(e)
		check(f.Close())
	}
	return report["passed"] == true
}
func main() {
	a := os.Args
	switch {
	case len(a) == 2 && a[1] == "linux":
		if !phase(os.Stdin, os.Stdout).Complete {
			os.Exit(1)
		}
	case len(a) == 3 && a[1] == "windows":
		if !windows(a[2]) {
			os.Exit(1)
		}
	case len(a) == 4 && a[1] == "timings":
		timings(a[2], a[3])
	default:
		panic("expected linux | windows FILE | timings RUN_ID DIR")
	}
}
