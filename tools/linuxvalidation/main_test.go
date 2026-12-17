package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func rejected(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected rejection")
		}
	}()
	f()
}
func TestPlan(t *testing.T) {
	src := os.DirFS("../..")
	t.Setenv("PATH", "")
	p := makePlan(src, ".", nil, 90)
	if !slices.Equal(p.Groups, []string{"candidatebuild", "trap-runtime"}) || len(p.Commands) != 2 {
		t.Fatal(p)
	}
	p = makePlan(src, ".", []string{"cli", "cli"}, 30)
	if len(p.Commands) != 1 || p.Commands[0].Group != "cli" {
		t.Fatal(p)
	}
	for _, names := range [][]string{{"invalid"}, {"cli"}} {
		rejected(t, func() { makePlan(fstest.MapFS{}, ".", names, 1) })
	}
	b := []byte("func TestLinuxFileCLI(t *testing.T) {}")
	rejected(t, func() {
		makePlan(fstest.MapFS{"internal/cli/a_test.go": {Data: b}, "internal/cli/b_test.go": {Data: b}}, ".", []string{"cli"}, 1)
	})
	t.Setenv("FAIRYC_CHILD", "yes")
	t.Setenv("GOPROXY", "online")
	env := environment()
	if !slices.Contains(env, "GOPROXY=off") || !slices.Contains(env, "GOTOOLCHAIN=local") || slices.Contains(env, "FAIRYC_CHILD=yes") || slices.Contains(env, "GOPROXY=online") {
		t.Fatal("environment")
	}
}
func TestEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events")
	pass := "{\"Action\":\"pass\",\"Test\":\"T\"}\n"
	for _, tc := range []struct {
		data, status string
		bad, failed  bool
	}{
		{pass, "pass", false, false}, {"", "missing", false, false}, {pass + pass, "pass", true, false},
		{`{"Action":"skip","Test":"T"}`, "skip", false, false},
		{pass + `{"Action":"skip","Test":"T/sub"}`, "partial", false, false},
		{`{"Action":"fail","Test":"T"}`, "fail", false, true},
		{pass + `{"Action":"build-fail"}`, "pass", false, true},
	} {
		check(os.WriteFile(path, []byte(tc.data), 0600))
		r := summarize(path, []string{"T"})
		if r["complete"] != (tc.data == pass) || r["packageFailed"] != tc.failed || r["roots"].(map[string]object)["T"]["status"] != tc.status || (len(r["parseErrors"].([]string)) > 0) != tc.bad {
			t.Fatal(r)
		}
	}
	for _, bad := range []string{"?", "null", "[]", "{}", `{"Action":42}`, `{"Action":"pass","Test":null}`, `{"Action":"pass","Output":[]}`, `{"Action":"pass","Package":true}`} {
		check(os.WriteFile(path, []byte(pass+bad), 0600))
		if summarize(path, []string{"T"})["complete"] != false {
			t.Fatal(bad)
		}
	}
}
func TestCollection(t *testing.T) {
	p := makePlan(os.DirFS("../.."), ".", nil, 100)
	for _, tc := range []struct {
		what string
		want int
	}{{"ok", 0}, {"probe", 9}, {"fail", 5}, {"interrupt", 130}, {"skip", 3}, {"invalid", 1}} {
		t.Run(tc.what, func(t *testing.T) {
			dir := t.TempDir()
			called := 0
			run := func(ctx context.Context, root, dir, n string, args []string, deadline int) object {
				r := object{"effectiveExitCode": 0, "stdout": n, "argv": args}
				if tc.what == "probe" && n == probes[0].name {
					r["effectiveExitCode"] = 9
				}
				if g, ok := groups[n]; ok {
					if !slices.Equal(args, p.Commands[called].Args) || deadline != 130 {
						t.Fatal(args)
					}
					called++
					action := "pass"
					switch tc.what {
					case "skip":
						action = "skip"
					case "fail":
						r["effectiveExitCode"] = 4 + called
					case "interrupt":
						r["interrupted"] = true
						r["effectiveExitCode"] = 130
					}
					var out strings.Builder
					for _, test := range g.tests {
						fmt.Fprintf(&out, "{\"Test\":%q,\"Action\":%q}\n", test, action)
					}
					if tc.what == "invalid" {
						out.WriteString("null\n")
					}
					check(os.WriteFile(filepath.Join(dir, n), []byte(out.String()), 0600))
				}
				return r
			}
			if code := collect(t.Context(), p, dir, run); code != tc.want {
				t.Fatal(code)
			}
			var rec struct {
				Commands   []object
				Complete   bool
				ExitCode   int
				FinishedAt string
			}
			check(json.Unmarshal(read(filepath.Join(dir, "receipt.json")), &rec))
			if len(rec.Commands) != 2 || rec.Complete != (tc.want == 0) || rec.ExitCode != tc.want || rec.FinishedAt == "" {
				t.Fatal(rec)
			}
			if tc.want == 130 {
				if called != 1 || rec.Commands[1]["status"] != "not-run" {
					t.Fatal(rec)
				}
			} else if called != 2 {
				t.Fatal(called)
			}
		})
	}
}
