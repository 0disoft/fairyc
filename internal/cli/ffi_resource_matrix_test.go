//go:build amd64 && (linux || windows)

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindContractProposals(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "api.h", `/* @ffi_owned(Result) @ffi_release(dispose) */
void *obtain(void);
void dispose(void *item);
/* @ffi_borrow(Result) */
void *bad_open(void);
void bad_close(void *);
/* @ffi_parent(missing_open) */
int orphan_open(void *parent, void **out);
int orphan_close(void *p);
/* @ffi_out_owned(out) @ffi_borrow(out) */
int ambiguous_open(void **out);
int ambiguous_close(void *p);
int wrong_create(void **out);
void wrong_destroy(void *);
int other_open(int n, void **out);
int other_close(void *p);
`)
	code, out, diag := runForTest([]string{"bind", "api.h", "--suggest-contracts"}, root)
	var report struct {
		Schema, HeaderSHA256 string
		Candidates           []struct {
			Contract       map[string]any
			Evidence       []string
			RequiresReview bool
		}
	}
	if code != 0 || diag != "" || json.Unmarshal([]byte(out), &report) != nil || report.Schema != "fairyc.handle-suggestions/v1" || len(report.HeaderSHA256) != 64 || len(report.Candidates) != 2 {
		t.Fatal(code, out, diag)
	}
	first := report.Candidates[0]
	if !first.RequiresReview || first.Contract["acquire"] != "obtain" || first.Contract["release"] != "dispose" || first.Contract["output"] != "owned" || first.Contract["effects"] != nil || !strings.Contains(strings.Join(first.Evidence, " "), "@ffi_owned(Result)") || report.Candidates[1].Contract["output"] != "out_owned" {
		t.Fatal(out)
	}
	writeWorkspaceFile(t, root, "plan.json", out)
	generate := []string{"bind", "api.h", "--contracts", "plan.json", "--output", "reviewed.fy"}
	reject := func() {
		t.Helper()
		if code, out, diag := runForTest(generate, root); code == 0 || out != "" || diag == "" {
			t.Fatal(code, out, diag)
		}
		if _, err := os.Stat(filepath.Join(root, "reviewed.fy")); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	reject()
	save := func() {
		t.Helper()
		plan := map[string]any{"schema": "fairyc.handles/v3", "resources": []any{first.Contract}}
		data, err := json.Marshal(plan)
		if err != nil {
			t.Fatal(err)
		}
		writeWorkspaceFile(t, root, "plan.json", string(data))
	}
	save()
	reject()
	first.Contract["effects"] = []string{}
	save()
	if code, out, diag := runForTest(generate, root); code != 0 || out != "" || diag != "" {
		t.Fatal(code, out, diag)
	}
	if !strings.Contains(string(readSourceFixture(t, root, "reviewed.fy")), "dispose(self.handle)") {
		t.Fatal("missing approved release")
	}
}

func TestResourceLibraryMatrix(t *testing.T) {
	for _, tc := range []struct {
		example, module, header, cleanup string
		expected                         []string
	}{
		{"sqlite_resource", "sqlite", "sqlite", "Database.handle", []string{"success result=42 events=OPSFC", "open-error result=-10 events=OC", "no-handle result=-10 events=-", "prepare-error result=-20 events=OC", "step-error result=-30 events=OPSFC", "early-return result=-40 events=OPFC", "explicit-close result=42 events=OPSFCX"}},
		{"zlib_resource", "stream", "zlib", "Stream.handle", []string{"success result=7 acquired=1 ended=1", "init-error result=-10 acquired=0 ended=0", "data-error result=-20 acquired=1 ended=1", "early-return result=-30 acquired=1 ended=1", "explicit-close result=7 acquired=1 ended=1"}},
		{"libpng_resource", "image", "png", "Writer.handle", []string{"success result=42 acquired=1 destroyed=1", "init-error result=-10 acquired=0 destroyed=0", "early-return result=-20 acquired=1 destroyed=1", "transfer result=42 acquired=1 destroyed=1"}},
	} {
		t.Run(tc.example, func(t *testing.T) {
			root := t.TempDir()
			adapter := "native/" + tc.header + "_adapter"
			for _, name := range []string{"fairy.toml", "fairy.lock", "fairy.linux.json", "fairy.windows.json", "src/main.fy", "src/" + tc.module + ".fy", adapter + ".c", adapter + ".h"} {
				writeWorkspaceFile(t, root, name, string(readSourceFixture(t, filepath.Join("..", "..", "examples", tc.example), name)))
			}
			run := func(args ...string) string {
				t.Helper()
				code, out, diag := runForTest(args, root)
				if code != 0 || diag != "" {
					t.Fatal(args, code, out, diag)
				}
				return strings.ReplaceAll(out, "\r\n", "\n")
			}
			run("check", "--locked")
			review := run("ffi-check", tc.module, "--header", adapter+".h", "--ownership-report")
			if !strings.Contains(review, "cleanup "+tc.cleanup+" ") {
				t.Fatal(review)
			}
			proposals := run("bind", adapter+".h", "--suggest-contracts")
			if tc.module == "sqlite" {
				if !strings.Contains(proposals, `"consume":"consume_success"`) || !strings.Contains(proposals, `"parent":"DemoOpenHandle"`) {
					t.Fatal(proposals)
				}
			} else if !strings.Contains(proposals, `"output":"out_owned_success"`) || !strings.Contains(review, "cleanup "+tc.cleanup+" verified") {
				t.Fatal(proposals, review)
			}
			if os.Getenv("FAIRYC_TEST_RESOURCE_LIBS") != "1" {
				return
			}
			run("prepare", "--all")
			want := strings.Join(tc.expected, " ok\n") + " ok\n"
			for _, args := range [][]string{{"run", "--locked"}, {"run", "--locked", "--release"}} {
				if got := run(args...); got != want {
					t.Fatalf("%v: %q, want %q", args, got, want)
				}
			}
		})
	}
}
