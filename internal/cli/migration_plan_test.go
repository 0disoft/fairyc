package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestV324MigrationPlan(t *testing.T) {
	for _, step := range []string{"1", "2"} {
		root := boundaryProject(t, "v"+step)
		to := "2"
		if step == "2" {
			to = "3"
		}
		cmd := "migrate --from " + step + " --to " + to
		snapshot := func() map[string][32]byte {
			files := map[string][32]byte{}
			err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					files[path] = [32]byte{}
					return nil
				}
				data, err := os.ReadFile(path)
				files[path] = sha256.Sum256(data)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return files
		}
		before := snapshot()
		code, out, diag := runForTest(strings.Fields(cmd+" --check --json"), root)
		var p migrationPlan
		if code != ExitFormattingDifference || diag != "" || json.Unmarshal([]byte(out), &p) != nil || p.Schema != "fairyc.migration-plan/v1" || p.Status != "equal" || !p.Ready || len(p.Differences) != 0 || p.Reason != "" || !reflect.DeepEqual(before, snapshot()) {
			t.Fatal(code, out, diag)
		}
		if len(p.Files) < 2 || p.Files[0].File != "fairy.toml" || p.Files[len(p.Files)-1].File != "fairy.lock" || len(p.Files[len(p.Files)-1].After) != 64 {
			t.Fatal(out)
		}
		if c, _, _ := runForTest(strings.Fields(cmd+" --write --json"), root); c == 0 || !reflect.DeepEqual(before, snapshot()) {
			t.Fatal("accepted JSON write")
		}
		if step == "2" {
			putBoundary(t, root, indirectFFI)
			if c, _, e := runForTest([]string{"check"}, root); c != 0 {
				t.Fatal(e)
			}
			before = snapshot()
			code, out, diag = runForTest(strings.Fields(cmd+" --check --json"), root)
			if code == 0 || json.Unmarshal([]byte(out), &p) != nil || p.Ready || p.Status != "unavailable" || len(p.Differences) != 0 || p.Reason == "" || !reflect.DeepEqual(before, snapshot()) {
				t.Fatal(code, out, diag)
			}
			if c, _, _ := runForTest(strings.Fields(cmd+" --write"), root); c != code || !reflect.DeepEqual(before, snapshot()) {
				t.Fatal("blocked write changed workspace or exit code", c, code)
			}
		}
	}
}

func TestV324MigrationDifferences(t *testing.T) {
	program := func() mir.Program {
		span := hir.Span{Source: "src/main.fy"}
		return mir.Program{ForeignFunctions: []mir.ForeignFunction{{Name: "read", Span: span}}, Functions: []mir.Function{{Name: "main", Span: span, Resources: []mir.ResourceLocal{{Type: hir.TypeI32}}, CleanupPaths: []mir.CleanupPathFact{{Actions: []mir.CleanupAction{{Kind: "drop"}}}}, ResultBranches: []mir.ResultBranchFact{{ErrorCleanupActions: []mir.CleanupAction{{Kind: "drop"}}}}}}}
	}
	w := workspaceloader.Workspace{}
	for field, change := range map[string]func(*mir.Function, *mir.ForeignFunction){
		"execution": func(f *mir.Function, _ *mir.ForeignFunction) { f.Execution = "frame.update" },
		"loans":     func(f *mir.Function, _ *mir.ForeignFunction) { f.Loans = []mir.Loan{{Entity: "value"}} },
		"returnOrigins": func(f *mir.Function, _ *mir.ForeignFunction) {
			f.ReturnOrigins = []mir.ReturnOrigin{{Entity: "value", Returned: true}}
		},
		"foreign.name":                   func(_ *mir.Function, f *mir.ForeignFunction) { f.Name = "other" },
		"foreign.linkName":               func(_ *mir.Function, f *mir.ForeignFunction) { f.LinkName = "other" },
		"foreign.abi":                    func(_ *mir.Function, f *mir.ForeignFunction) { f.ABI = "C" },
		"foreign.ownership":              func(_ *mir.Function, f *mir.ForeignFunction) { f.Ownership = "owned" },
		"foreign.result":                 func(_ *mir.Function, f *mir.ForeignFunction) { f.ResultType = hir.TypeI32 },
		"foreign.parameters":             func(_ *mir.Function, f *mir.ForeignFunction) { f.ParameterTypes = []hir.Type{hir.TypeI32} },
		"name":                           func(f *mir.Function, _ *mir.ForeignFunction) { f.Name = "other" },
		"result":                         func(f *mir.Function, _ *mir.ForeignFunction) { f.ResultType = hir.TypeI32 },
		"parameters":                     func(f *mir.Function, _ *mir.ForeignFunction) { f.ParameterTypes = []hir.Type{hir.TypeI32} },
		"effects":                        func(f *mir.Function, _ *mir.ForeignFunction) { f.Effects = []hir.Effect{"io"} },
		"dropGlueFor":                    func(f *mir.Function, _ *mir.ForeignFunction) { f.DropGlueFor = hir.TypeI32 },
		"cleanup[0].exit":                func(f *mir.Function, _ *mir.ForeignFunction) { f.CleanupPaths[0].ExitKind = "return" },
		"cleanup[0].actions[0].kind":     func(f *mir.Function, _ *mir.ForeignFunction) { f.CleanupPaths[0].Actions[0].Kind = "move" },
		"cleanup[0].actions[0].resource": func(f *mir.Function, _ *mir.ForeignFunction) { f.CleanupPaths[0].Actions[0].Binding.StartByte = 1 },
		"branches[0].evaluations":        func(f *mir.Function, _ *mir.ForeignFunction) { f.ResultBranches[0].EvaluationCount++ },
		"branches[0].error":              func(f *mir.Function, _ *mir.ForeignFunction) { f.ResultBranches[0].ErrorPayload = "err" },
		"branches[0].success":            func(f *mir.Function, _ *mir.ForeignFunction) { f.ResultBranches[0].SuccessPayload = "ok" },
		"branches[0].deadOn": func(f *mir.Function, _ *mir.ForeignFunction) {
			f.ResultBranches[0].ResultTemporaryDeadOn = []string{"ok"}
		},
		"branches[0].errorCleanup[0].kind": func(f *mir.Function, _ *mir.ForeignFunction) {
			f.ResultBranches[0].ErrorCleanupActions[0].Kind = "move"
		},
	} {
		p := program()
		change(&p.Functions[0], &p.ForeignFunctions[0])
		d := migrationDifferences(w, w, program(), p)
		if len(d) != 1 || d[0].Field != field || d[0].Reason == "" || d[0].Function == "" || d[0].File != "src/main.fy" || reflect.DeepEqual(d[0].Before, d[0].After) {
			t.Fatal(field, d)
		}
		if _, err := json.Marshal(d); err != nil {
			t.Fatal(err)
		}
	}
	unbound := program()
	unbound.Functions[0].CleanupPaths[0].Actions[0].Binding.StartByte = 1
	reverse := migrationDifferences(w, w, unbound, program())
	if len(reverse) != 1 || reverse[0].Field != "cleanup[0].actions[0].resource" || reverse[0].Before != "unbound" || reverse[0].After == "unbound" {
		t.Fatal(reverse)
	}

	p := program()
	f := &p.Functions[0]
	f.Resources[0].Binding.StartByte = 10
	f.CleanupPaths[0].Actions[0].Binding = f.Resources[0].Binding
	f.ResultBranches[0].ErrorCleanupActions[0].Binding = f.Resources[0].Binding
	if d := migrationDifferences(w, w, program(), p); len(d) != 0 {
		t.Fatal(d)
	}
}

func TestV3MigrationPlanMatchesPublishedFiles(t *testing.T) {
	for _, existing := range []bool{false, true} {
		root := boundaryProject(t, "v2")
		if existing {
			lockTestWorkspace(t, root)
		}
		before := remoteTree(t, root)
		cmd := "migrate --from 2 --to 3 "
		code, out, diag := runForTest(strings.Fields(cmd+"--check --json"), root)
		var plan migrationPlan
		if code != ExitFormattingDifference || diag != "" || json.Unmarshal([]byte(out), &plan) != nil || plan.From != 2 || plan.To != 3 || !plan.Ready || plan.Status != "equal" || len(plan.Files) != 2 || !reflect.DeepEqual(before, remoteTree(t, root)) {
			t.Fatal(code, out, diag)
		}
		if code, _, diag := runForTest(strings.Fields(cmd+"--write"), root); code != 0 {
			t.Fatal(diag)
		}
		for i, path := range []string{"fairy.toml", "fairy.lock"} {
			change := plan.Files[i]
			if change.File != path || change.After != fmt.Sprintf("%x", sha256.Sum256(readSourceFixture(t, root, path))) {
				t.Fatal(change)
			}
			backup := ".fairyc-v2-backup/" + path
			if path == "fairy.lock" && !existing {
				if _, err := os.Stat(filepath.Join(root, backup)); !os.IsNotExist(err) || change.Before != "" {
					t.Fatal(change, err)
				}
			} else if change.Before != fmt.Sprintf("%x", sha256.Sum256(readSourceFixture(t, root, backup))) {
				t.Fatal(change)
			}
		}
		if code, _, diag := runForTest([]string{"test", "--locked"}, root); code != 0 {
			t.Fatal(diag)
		}
	}
}

func TestV3MigrationBlockedPlan(t *testing.T) {
	for _, tc := range []struct{ name, status, why string }{
		{"backup", "equal", "move its backup outside the workspace"},
		{"one unsupported module", "unavailable", "correct ownership and cleanup contracts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := boundaryProject(t, "v2")
			if tc.name == "backup" {
				if err := os.Mkdir(filepath.Join(root, ".fairyc-v2-backup"), 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				src := strings.Split(indirectFFI, "main()")[0]
				if err := os.WriteFile(filepath.Join(root, "src", "other.fy"), []byte(src), 0600); err != nil {
					t.Fatal(err)
				}
			}
			lockTestWorkspace(t, root)
			if c, _, d := runForTest([]string{"check", "--locked"}, root); c != 0 {
				t.Fatal(d)
			}
			before := remoteTree(t, root)
			cmd := "migrate --from 2 --to 3 "
			code, out, diag := runForTest(strings.Fields(cmd+"--check --json"), root)
			var p migrationPlan
			if code == 0 || code == ExitFormattingDifference || diag != "" || json.Unmarshal([]byte(out), &p) != nil || p.Ready || p.Status != tc.status || !strings.Contains(p.Reason, tc.why) || len(p.Files) != 2 || len(p.Differences) != 0 || !reflect.DeepEqual(before, remoteTree(t, root)) {
				t.Fatal(code, out, diag)
			}
			if tc.status == "unavailable" && (!strings.Contains(p.Reason, "other.fy") || !strings.Contains(p.Reason, "public_read reaches read_int: unchecked")) {
				t.Fatal(p.Reason)
			}
			for _, mode := range []string{"--check", "--write"} {
				c, _, d := runForTest(strings.Fields(cmd+mode), root)
				if c != code || !strings.Contains(d, tc.why) || !reflect.DeepEqual(before, remoteTree(t, root)) {
					t.Fatal(mode, c, d)
				}
			}
		})
	}
}
