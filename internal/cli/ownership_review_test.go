package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const reviewPrefix = `module main;
@ffi_owned(Result) unsafe extern C fn ptr mut void acquire();
@ffi_consume(h) unsafe extern C fn void release(ptr mut void h);
fn Result<i32,i32> step(){return .ok(1);}
fn Result<i32,i32> work(bool flag){
 let ptr mut void raw=unsafe{acquire()};
`
const reviewEnd = `
 return .ok(1);
}
fn i32 main(){return 0;}`

func readOwnershipReview(t *testing.T, root string, want int, args ...string) ownershipReview {
	t.Helper()
	code, out, diag := runForTest(args, root)
	var r ownershipReview
	if code != want || json.Unmarshal([]byte(out), &r) != nil || r.Schema != "fairyc.ownership-review/v1" || r.Paths == nil {
		t.Fatal(args, code, out, diag)
	}
	return r
}

func TestExplainOwnershipPaths(t *testing.T) {
	const consume = "unsafe{release(raw);};"
	for _, tc := range []struct{ body, status, events string }{
		{"if(flag){return .err(1);}" + consume, "missing", "then return"},
		{"if(flag){" + consume + "}", "missing", "else return"},
		{"let i32 n=step()?;" + consume, "missing", "propagate"},
		{"let ptr mut void other=raw;" + consume, "unknown", "unknown"},
		{"if(flag){" + consume + "}else{" + consume + "}", "verified", "then consume"},
		{strings.Repeat("if(flag){", 24) + "return .err(1);" + strings.Repeat("}", 24) + consume, "missing", strings.Repeat("then ", 15) + "return"},
	} {
		t.Run(tc.events, func(t *testing.T) {
			src := reviewPrefix + tc.body + reviewEnd
			root := writeWorkspaceSessionFixture(t, src)
			code := ExitSourceDiagnostics
			if tc.status == "verified" {
				code = ExitSuccess
			}
			r := readOwnershipReview(t, root, code, "explain", "ownership", "src/main.fy:6", "--paths", "--json")
			if len(r.Paths) != 1 || r.Paths[0].Name != "raw" || r.Paths[0].Status != tc.status || r.SourceVerified != (code == 0) || r.Paths[0].Truncated != (strings.Count(tc.body, "if(") > 15) {
				t.Fatalf("%+v", r)
			}
			var events []string
			for _, step := range r.Paths[0].Steps {
				events = append(events, step.Kind)
				if step.At.File != "main.fy" || step.At.Start < len(reviewPrefix) || step.At.End > len(src) || step.At.Start >= step.At.End {
					t.Fatal(step)
				}
			}
			if strings.Join(events, " ") != tc.events {
				t.Fatal(events)
			}
			atlas := readOwnershipReview(t, root, code, "experimental", "atlas-ownership", "main", "--json")
			if atlas.Header != "not_checked" || !reflect.DeepEqual(atlas.Paths, r.Paths) {
				t.Fatal(atlas)
			}
			if code != 0 {
				partial := readOwnershipReview(t, root, code, "ffi-check", "main", "--header", "absent.h", "--ownership-report", "--strict", "--json")
				if partial.Status != "partial" || partial.Header != "not_checked" || !reflect.DeepEqual(partial.Paths, r.Paths) {
					t.Fatal(partial)
				}
			}
		})
	}
}

func TestExplainOwnershipExitLine(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, reviewPrefix+"if(flag){\nreturn .err(1);}\nunsafe{release(raw);};"+reviewEnd)
	code, out, diag := runForTest([]string{"explain", "ownership", "src/main.fy:8", "--paths"}, root)
	if code != ExitSourceDiagnostics || !strings.Contains(out, "acquisition raw missing main.fy:6\n  then main.fy:7\n  return main.fy:8") {
		t.Fatal(code, out, diag)
	}
}

func TestExplainOwnershipMoveJSON(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, "module main; resource R {cleanup{}} fn void take(R r){} fn i32 main(){let R item=R{};\ntake(item);return 0;}")
	r := readOwnershipReview(t, root, 0, "explain", "ownership", "src/main.fy:2", "--json")
	if len(r.Uses) != 2 || r.Uses[0].Action != "acquire" || r.Uses[1].Action != "move" || r.Uses[1].Declaration == nil || *r.Uses[1].Declaration != *r.Uses[0].Declaration {
		t.Fatal(r)
	}
}

func TestExplainOwnershipUnchecked(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, "module main; @ffi_unchecked unsafe extern C fn void inspect(ptr mut void h); fn i32 main(){\nunsafe{inspect(null);}; return 0;}")
	for _, args := range [][]string{{"explain", "ownership", "src/main.fy:2", "--json"}, {"experimental", "atlas-ownership", "main", "--json"}} {
		r := readOwnershipReview(t, root, 0, args...)
		if r.Status != "unchecked" || !r.SourceVerified || r.Header != "not_checked" {
			t.Fatal(r)
		}
	}
}
