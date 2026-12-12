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

func TestFFILoopObligations(t *testing.T) {
	const release = "unsafe{release(raw);};"
	const acquire = "let ptr mut void raw=unsafe{acquire()};"
	for _, tc := range []struct{ name, body, status, step string }{
		{"stable", "var i32 i=0;while(i<3){i+=1;if(flag){continue;}break;}" + release, "verified", "consume"},
		{"nested", "for(var i32 i=0;i<2;i+=1){while(flag){break;}continue;}" + release, "verified", "consume"},
		{"early", "while(flag){return .err(1);}" + release, "missing", "return"},
		{"changed-back", "while(flag){" + release + "continue;}" + release, "unknown", "unknown"},
		{"changed-exit", "while(flag){" + release + "break;}" + release, "unknown", "unknown"},
		{"consumed-return", "while(flag){" + release + "return .ok(1);}" + release, "verified", "consume"},
		{"zero", "while(flag){break;}", "missing", "return"},
		{"propagate", "var i32 i=0;while(flag){i=step()?;}" + release, "missing", "propagate"},
		{"alias", "while(flag){let ptr mut void alias=raw;break;}" + release, "unknown", "unknown"},
		{"per-iteration", "while(flag){" + acquire + "if(flag){" + release + "continue;}" + release + "break;}", "verified", "consume"},
		{"break", "while(flag){" + acquire + "if(flag){break;}" + release + "}", "missing", "break"},
		{"continue", "while(flag){" + acquire + "if(flag){continue;}" + release + "}", "missing", "continue"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := reviewPrefix
			if strings.Contains(tc.body, acquire) {
				prefix = strings.Replace(prefix, acquire, "", 1)
			}
			root := writeWorkspaceSessionFixture(t, prefix+tc.body+reviewEnd)
			want := ExitSourceDiagnostics
			if tc.status == "verified" {
				want = 0
			}
			r := readOwnershipReview(t, root, want, "experimental", "atlas-ownership", "main", "--json")
			if len(r.Paths) != 1 || r.Paths[0].Status != tc.status {
				t.Fatal(r)
			}
			steps := r.Paths[0].Steps
			if len(steps) == 0 || steps[len(steps)-1].Kind != tc.step {
				t.Fatal(steps)
			}
			if code, _, diag := runForTest([]string{"check"}, root); code != want {
				t.Fatal(code, diag)
			}
		})
	}
}

func TestSpecializedDependentFactories(t *testing.T) {
	const prefix = `module main;
 resource DB {cleanup{}}
 resource Child {cleanup{}}
 resource Row {cleanup{}}
 @depends_on(this) fn Child DB::child(ref DB this){return Child{};}
 @depends_on(this) fn Row Child::row(ref Child this){return Row{};}
 @depends_on(db) fn Child make<T>(T marker,ref DB db){discard marker;return Child{};}
 @closes(c) fn void finish(Child c){}
 @closes(r) fn void done(Row r){}
 fn void close(DB db){}
 fn i32 main(){let DB db=DB{};
 `
	for _, tc := range []struct{ body, want string }{
		{"let c=db.child();let r=c.row();done(r);finish(c);close(db);", ""},
		{"let c=db.child();close(db);", "E1110"},
		{"let c=db.child();let r=c.row();finish(c);", "E1110"},
		{"let c=make<i32>(1,ref db);finish(c);close(db);", ""},
		{"let c=make<i32>(1,ref db);close(db);", "E1110"},
		{"finish(db.child());", "bind a dependent"},
	} {
		root := writeWorkspaceSessionFixture(t, prefix+tc.body+"return 0;}")
		code, _, diag := runForTest([]string{"check"}, root)
		if tc.want == "" && code != 0 || tc.want != "" && (code != ExitSourceDiagnostics || !strings.Contains(diag, tc.want)) {
			t.Errorf("%s: %d %s", tc.body, code, diag)
		}
	}
}

func TestFFICleanupLoopReentry(t *testing.T) {
	const prefix = `module main;
 @ffi_consume(h) unsafe extern C fn void release(ptr mut void h);
 @ffi_owned(Result) unsafe extern C fn ptr mut void acquire();
 unsafe extern C fn i32 flag();
 resource Owner{ptr mut void h;cleanup{`
	const suffix = `}}
 fn i32 main(){let ptr mut void raw=unsafe{acquire()};let Owner item=Owner{.h=raw};return 0;}`
	const consume = "unsafe{release(this.h);};"
	for _, tc := range []struct {
		name, body string
		repeated   bool
	}{
		{"fallthrough", "for(var i32 i=0;i<2;i+=1){" + consume + "}", true},
		{"continue", "while(unsafe{flag()}==0){" + consume + "continue;}", true},
		{"nested", "while(unsafe{flag()}==0){while(unsafe{flag()}==0){" + consume + "break;}}", true},
		{"break", "while(unsafe{flag()}==0){" + consume + "break;}", false},
		{"after", "for(var i32 i=0;i<2;i+=1){continue;}" + consume, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeWorkspaceSessionFixture(t, prefix+tc.body+suffix)
			want := ExitSuccess
			if tc.repeated {
				want = ExitSourceDiagnostics
			}
			if code, _, diag := runForTest([]string{"check"}, root); code != want || tc.repeated && !strings.Contains(diag, "cleanup loop can consume Owner.h more than once") {
				t.Fatal(code, diag)
			}
			report := readOwnershipReview(t, root, want, "experimental", "atlas-ownership", "main", "--json")
			if report.SourceVerified == tc.repeated {
				t.Fatal(report)
			}
		})
	}
}
