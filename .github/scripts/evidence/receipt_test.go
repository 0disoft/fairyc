package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/0disoft/fairyc/internal/mixedstack"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(sha string) map[string]any {
	var rows []mixedstack.Observation
	h := strings.Repeat("a", 64)
	for _, name := range []string{"walk-and-c-boundary-catch", "callback-trap-no-unwind", "reject-handler-address", "reject-handler-data", "reject-caller-stack"} {
		for _, profile := range []string{"low", "optimized"} {
			r := mixedstack.Observation{Case: name, Profile: profile, Toolchain: "fixture", RuntimeFunctions: 434, Exit: 134, TrapCode: 6, TrapCategory: "assertion-failed", TrapControlHex: "06", ImageSHA256: h, FairySourceSHA256: h, GeneratedCSHA256: h, CompanionSHA256: h, CallerSHA256: h, CalleeSHA256: h}
			add := func(k string, v ...int64) { r.Trace = append(r.Trace, mixedstack.Event{Kind: k, Values: v}) }
			if name == "callback-trap-no-unwind" {
				add("callback", 1000, 13, 1)
			} else {
				add("callback", 1000, 40, 1)
				for i := int64(0); i < 3; i++ {
					add("frame", i, 2000+i, 4000+32*i)
				}
				v := []int64{5000, 5000, 6000, 6000, 7000, 7000, 8000, 8000, 9000}
				switch name {
				case "reject-handler-address":
					v[1]++
				case "reject-handler-data":
					v[3] += 4
				case "reject-caller-stack":
					v[7] += 8
				}
				add("handler", v...)
				if name == "walk-and-c-boundary-catch" {
					r.Exit = 42
					r.TrapCode = 0
					r.TrapCategory = ""
					r.TrapControlHex = ""
					add("frame", 3, 7000, 8000)
					add("result", 41, 1, 1, 1)
				} else {
					add("result", -99, 1, 1, 1)
				}
			}
			rows = append(rows, r)
		}
	}
	return map[string]any{"schema": "fairyc.windows-mixed-stack/v1", "passed": true, "sourceRevision": sha, "rows": rows}
}
func TestReceipt(t *testing.T) {
	rev, e := exec.Command("git", "rev-parse", "HEAD").Output()
	check(e)
	sha := strings.TrimSpace(string(rev))
	env := map[string]string{"SOURCE_SHA": sha, "CANDIDATE_SHA": sha, "WORKFLOW_SHA": strings.Repeat("b", 40), "GITHUB_RUN_ID": "123", "GITHUB_RUN_ATTEMPT": "2", "SMOKE_OUTCOME": "success"}
	encode := func(v any) []byte { b, e := json.Marshal(v); check(e); return b }
	raw := encode(fixture(sha))
	run := func(b []byte, m map[string]string, rev string, want bool) {
		t.Helper()
		r := collect(b, func(k string) string { return m[k] }, rev)
		if r["passed"] != want || r["evidenceSHA256"] != fmt.Sprintf("%x", sha256.Sum256(b)) {
			t.Fatal(r["errors"])
		}
		if want && len(r["rows"].([]json.RawMessage)) != 10 {
			t.Fatal("missing rows")
		}
	}
	run(raw, env, sha, true)
	run(raw, env, strings.Repeat("d", 40), false)
	for _, s := range []string{"", "{", "[]", "null"} {
		run([]byte(s), env, sha, false)
	}
	for k, v := range map[string]string{"SOURCE_SHA": "invalid", "CANDIDATE_SHA": "other", "WORKFLOW_SHA": "", "GITHUB_RUN_ID": "", "GITHUB_RUN_ATTEMPT": "0", "SMOKE_OUTCOME": "failure"} {
		m := maps.Clone(env)
		m[k] = v
		run(raw, m, sha, false)
	}
	for k, v := range map[string]any{"schema": "old", "passed": false, "sourceRevision": "other", "rows": []int{}} {
		f := fixture(sha)
		f[k] = v
		run(encode(f), env, sha, false)
	}
	for i := range 18 {
		f := fixture(sha)
		rows := f["rows"].([]mixedstack.Observation)
		r := &rows[0]
		switch i {
		case 0:
			rows[0] = rows[1]
		case 1:
			r.ImageSHA256 = "bad"
		case 2:
			r.Exit = 0
		case 3:
			r.Profile = "other"
		case 4:
			r.RuntimeFunctions = 0
		case 5:
			rows[2].TrapCode = 5
		case 6:
			rows[2].TrapControlHex = ""
		case 7:
			rows[2].TrapCategory = "bounds"
		case 8:
			r.Trace = r.Trace[:6]
		default:
			pair := [][2]int{{0, 1}, {1, 0}, {2, 2}, {4, 0}, {4, 2}, {4, 4}, {4, 6}, {6, 0}, {6, 1}}[i-9]
			r.Trace[pair[0]].Values[pair[1]] = -1
		}
		run(encode(f), env, sha, false)
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	dir := t.TempDir()
	summary := filepath.Join(dir, "summary")
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	path := filepath.Join(dir, "receipt")
	check(os.WriteFile(path, raw, 0600))
	exe := filepath.Join(dir, "check.exe")
	if out, e := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}
	for _, want := range []bool{true, false} {
		data, e := exec.Command(exe, "windows", path).Output()
		var r struct {
			Passed                         bool
			SourceRevision, EvidenceSHA256 string
			Rows                           []any
		}
		check(json.Unmarshal(data, &r))
		if (e == nil) != want || r.Passed != want || r.SourceRevision != sha {
			t.Fatal(string(data))
		}
		if want {
			b, e := os.ReadFile(summary)
			check(e)
			if len(r.Rows) != 10 || !strings.Contains(string(b), r.EvidenceSHA256) || strings.Contains(string(b), `"trace"`) {
				t.Fatal(string(b))
			}
			check(os.Remove(path))
		}
	}
}
