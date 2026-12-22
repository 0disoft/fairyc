package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/genericplan"
	"github.com/0disoft/fairyc/internal/hir"
)

func TestMigrationChain(t *testing.T) {
	args := strings.Fields("migrate --from 1 --to 4 --check --json")
	check := func(root string, want int) (migrationChain, string) {
		t.Helper()
		before := remoteTree(t, root)
		code, out, diag := runForTest(args, root)
		var c migrationChain
		if code != want || diag != "" || json.Unmarshal([]byte(out), &c) != nil || c.Schema != "fairyc.migration-chain/v1" || c.Compiler == "" || !reflect.DeepEqual(before, remoteTree(t, root)) {
			t.Fatal(code, out, diag)
		}
		return c, out
	}
	var previous string
	for range 2 {
		root := boundaryProject(t, "v1")
		putBoundary(t, root, "module main;\nimport std::vec as vec;\npub fn i32 score(i32 x){if(x==0){return 1;}return x;}\npub fn i32 answer(){return score(0)+76;}\nfn i32 main(){return answer()-77;}\n")
		if code, _, diag := runForTest([]string{"lock"}, root); code != 0 {
			t.Fatal(diag)
		}
		chain, out := check(root, ExitFormattingDifference)
		if !chain.Ready || len(chain.Stages) != 3 || previous != "" && previous != out {
			t.Fatal(out)
		}
		previous = out
		var lock string
		for i, s := range chain.Stages {
			if !s.Plan.Ready || s.Plan.From != i+1 || s.Plan.To != i+2 || s.Plan.Status != "equal" || len(s.Target.Interfaces) == 0 || len(s.Target.Generics) == 0 {
				t.Fatal(out)
			}
			if i > 0 && !reflect.DeepEqual(chain.Stages[i-1].Target, s.Source) {
				t.Fatal("preview was not carried forward", out)
			}
			change := s.Plan.Files[len(s.Plan.Files)-1]
			if change.File != "fairy.lock" || i > 0 && change.Before != lock || change.After == change.Before {
				t.Fatal(change)
			}
			lock = change.After
		}
		if chain.Stages[0].Source.SDK != "2.0.0" || chain.Stages[0].Target.SDK != "2.2.0" || len(chain.Stages[0].Lines["src/main.fy"]) == 0 {
			t.Fatal(out)
		}
		before := remoteTree(t, root)
		if code, _, _ := runForTest(strings.Fields("migrate --from 1 --to 4 --write"), root); code != ExitInvalidInvocation || !reflect.DeepEqual(before, remoteTree(t, root)) {
			t.Fatal("accepted chained write", code)
		}
	}
	alloc := boundaryProject(t, "v1")
	putBoundary(t, alloc, "module main;\nimport std::bytes as bytes;\npub fn i32 answer(){let b=bytes::empty();return 77;}\nfn i32 main(){return answer()-77;}\n")
	if code, _, diag := runForTest([]string{"lock"}, alloc); code != 0 {
		t.Fatal(diag)
	}
	blocked, detail := check(alloc, ExitSourceDiagnostics)
	if blocked.Ready || len(blocked.Stages) != 3 || !strings.Contains(blocked.Stages[2].Plan.Reason, "E7103") || blocked.Stages[2].Plan.Ready {
		t.Fatal(detail)
	}
	root := boundaryProject(t, "v1")
	putBoundary(t, root, "module main;\nfn i32 main(){\n let bool edit=true;\n if(edit){return 0;}\n return 1;\n}\npub fn i32 answer(){return 77;}\n")
	converted, result := check(root, ExitFormattingDifference)
	if !converted.Ready || len(converted.Stages) != 3 {
		t.Fatal(result)
	}

	// Ambiguous uses still carry the original line, not the output line.
	root = boundaryProject(t, "v1")
	putBoundary(t, root, "module main;\nfn i32 main(){\n if(true){let bool edit=true;\n if(edit){return 0;}}\n return 1;\n}\n")
	c, out := check(root, ExitPackageFailure)
	if c.Ready || len(c.Stages) != 1 || !strings.Contains(c.Stages[0].Plan.Reason, "input line 4") {
		t.Fatal(out)
	}
}

func TestMigrationResourceIdentity(t *testing.T) {
	names := map[string]string{}
	for _, typ := range []string{"i32", "i64"} {
		names[typ] = migrationResourceName("vec", "Vec", []genericplan.Binding{{Parameter: "T", Type: genericplan.TypeID(typ)}})
	}
	base := migrationType(hir.ParseType("&$p2::vec::i32"), names)
	for _, other := range []string{"&mut $p2::vec::i32", "&$p2::vec::i64", "&$p1::vec::i32", "&$p2::other::i32"} {
		if migrationType(hir.ParseType(other), names) == base {
			t.Fatal(other)
		}
	}
}

func TestMigrationTrace24(t *testing.T) {
	root := boundaryProject(t, "v1")
	putBoundary(t, root, "module main;\nimport std::bytes as bytes;\npub fn i32 answer(){let b=bytes::empty();return 77;}\nfn i32 main(){return answer()-77;}\n")
	before := remoteTree(t, root)
	var previous string
	for range 2 {
		code, out, msg := runForTest(strings.Fields("migrate --from 1 --to 4 --check --json --trace"), root)
		var c migrationChain
		if code != ExitSourceDiagnostics || msg != "" || json.Unmarshal([]byte(out), &c) != nil || c.Schema != "fairyc.migration-chain/v2" || c.Ready || len(c.Stages) != 3 || previous != "" && out != previous || !reflect.DeepEqual(before, remoteTree(t, root)) {
			t.Fatal(code, out, msg)
		}
		previous = out
		r := c.Stages[2].Review
		if c.Stages[0].Review.Status != "automatic" || r.Status != "manual" || len(r.Diagnostics) != 1 {
			t.Fatal(out)
		}
		d := r.Diagnostics[0]
		if d.Code != "E7103" || d.Effect != "alloc" || d.Function != "$p1::main::answer" || len(d.Sites) < 2 || d.Sites[0].Original != 3 || d.Sites[0].File != "src/main.fy" || d.Sites[1].Role != "execution-drop" {
			t.Fatal(d)
		}
	}
}
