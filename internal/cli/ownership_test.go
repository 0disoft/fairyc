package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/interfacereview"
)

func TestOwnershipDiffDependency(t *testing.T) {
	before := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	after := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	const file = "libs/answer/src/answer.fy"
	const suffix = ` pub unsafe extern C fn i32 handle(ptr mut void x);`
	writeWorkspaceFile(t, before, file, workspaceSessionMemberSource+"@ffi_borrow(x)"+suffix)
	writeWorkspaceFile(t, after, file, workspaceSessionMemberSource+"@ffi_consume(x)"+suffix)
	args := []string{"ownership-diff", before, after}
	code, out, diag := runForTest(args, after)
	var r struct {
		Schema  string
		Changes []interfacereview.OwnershipChange
	}
	if code != 1 || diag != "" || json.Unmarshal([]byte(out), &r) != nil || r.Schema != "fairyc.ownership-diff/v1" || len(r.Changes) != 1 {
		t.Fatalf("%d %s %s", code, out, diag)
	}
	c := r.Changes[0]
	if c.Field != "ffi-ownership" || c.Symbol != "example.session.answer::answer::handle" || c.Before != "borrow," || c.After != "consume," {
		t.Fatal(c)
	}
	writeWorkspaceFile(t, after, file, workspaceSessionMemberSource+"@ffi_borrow(x)"+suffix)
	if code, _, diag := runForTest(args, before); code != 0 {
		t.Fatal(diag)
	}
	if _, err := os.Stat(filepath.Join(before, "fairy.lock")); !os.IsNotExist(err) {
		t.Fatal("comparison wrote lock")
	}
	writeWorkspaceFile(t, after, file, "module answer;")
	if code, out, _ := runForTest(args, before); code != ExitPackageFailure || out != "" {
		t.Fatal("invalid comparison admitted")
	}
}

func TestOwnershipWrapper(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource+`
 @ffi_consume_success(h) unsafe extern C fn i32 close_db(ptr mut void h);
 @ffi_consume(h) unsafe extern C fn i32 finish(ptr mut void h);`)
	code, out, diag := runForTest([]string{"ffi-wrap", "main"}, root)
	if code != 0 || !strings.Contains(out, "if (status == 0) *p0 = NULL;") || !strings.Contains(out, "finish(*p0);\n    *p0 = NULL;") {
		t.Fatalf("%d %s %s", code, out, diag)
	}
	check := []string{"ffi-wrap", "main", "--check", "handles.h"}
	writeWorkspaceFile(t, root, "handles.h", out)
	if code, _, diag := runForTest(check, root); code != 0 {
		t.Fatal(diag)
	}
	writeWorkspaceFile(t, root, "handles.h", out+" ")
	if code, _, _ := runForTest(check, root); code != 1 {
		t.Fatal("drift accepted")
	}
	writeWorkspaceFile(t, root, "src/main.fy", workspaceSessionRootSource+"@ffi_unchecked unsafe extern C fn i32 other(ptr mut void h);")
	if code, out, _ := runForTest([]string{"ffi-wrap", "main"}, root); code != ExitPackageFailure || out != "" {
		t.Fatal("unchecked header emitted")
	}
}

func TestOwnershipDiffDependentOrigin(t *testing.T) {
	const source = `module main;
 pub resource Parent{i32 id;cleanup{}}
 pub resource Child{i32 id;cleanup{}}
 %s pub fn Child create(ref Parent parent){return Child{.id=parent.id};}
 fn i32 main(){return 0;}`
	before := writeWorkspaceSessionFixture(t, strings.Replace(source, "%s", "", 1))
	after := writeWorkspaceSessionFixture(t, strings.Replace(source, "%s", "@depends_on(parent)", 1))
	code, out, diag := runForTest([]string{"ownership-diff", before, after}, after)
	if code != 1 || !strings.Contains(out, `"after":"DependsOn(0)"`) || !strings.Contains(out, `"field":"borrow-origin"`) {
		t.Fatalf("%d %s %s", code, out, diag)
	}
}

func TestOwnershipDiffTemplates(t *testing.T) {
	before := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	after := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	const path = "libs/answer/src/answer.fy"
	writeWorkspaceFile(t, before, path, workspaceSessionMemberSource+" @returns_borrow(a) pub fn ref T pick<T>(ref T a,ref T b){return a;}")
	args := []string{"ownership-diff", "--templates", before, after}
	for _, tc := range []struct{ decl, field string }{
		{"@returns_borrow(x) pub fn ref U pick<U>(ref U x,ref U y){return x;}", ""},
		{"@returns_borrow(y) pub fn ref U pick<U>(ref U x,ref U y){return y;}", "template-borrow-origin"},
		{"@returns_borrow(x) pub fn ref U pick<U>(ref U x,U y){return x;}", "template-signature"},
	} {
		writeWorkspaceFile(t, after, path, workspaceSessionMemberSource+" "+tc.decl)
		code, out, diag := runForTest(args, before)
		var r struct {
			Schema  string
			Changes []interfacereview.OwnershipChange
		}
		if json.Unmarshal([]byte(out), &r) != nil || r.Schema != "fairyc.ownership-diff/v2" || diag != "" || (tc.field == "" && (code != 0 || len(r.Changes) != 0)) || (tc.field != "" && (code != 1 || len(r.Changes) != 1 || r.Changes[0].Field != tc.field)) {
			t.Fatalf("%s: %d %s %s", tc.decl, code, out, diag)
		}
	}
	if code, _, _ := runForTest([]string{"ownership-diff", before, after}, before); code != ExitPackageFailure {
		t.Fatal("v1 silently accepted templates")
	}
	const provider = "module answer; pub fn T value<T>(T x){return x;}"
	for _, root := range []string{before, after} {
		writeWorkspaceFile(t, root, path, provider)
	}
	const client = "module main;import answer as answer;fn i32 main(){return answer::value<i32>(0);}"
	writeWorkspaceFile(t, before, "src/main.fy", client)
	writeWorkspaceFile(t, after, "src/main.fy", strings.Replace(client, "return", "let b=answer::value<bool>(false);return", 1))
	if code, out, diag := runForTest(args, before); code != 0 || !strings.Contains(out, `"changes":[]`) {
		t.Fatalf("client choices leaked into public diff: %d %s %s", code, out, diag)
	}
}

func TestOwnershipDiffFFI(t *testing.T) {
	const source = `module main;
 @ffi_borrow(x) unsafe extern C fn void use(ptr mut void x);
 @ffi_consume(x) unsafe extern C fn void finish(ptr mut void x);
 @ffi_consume(x) unsafe extern C fn void close(ptr mut void x);
 unsafe extern C fn i32 count();
 resource DB{cleanup{}}
 resource Child{ptr mut void h;cleanup{unsafe{finish(this.h);};}}
 @depends_on(db) fn Child open(ref DB db){return Child{.h=null};}
 fn i32 main(){return 0;}`
	before := writeWorkspaceSessionFixture(t, source)
	candidate := strings.NewReplacer("@ffi_borrow(x)", "@ffi_consume(x)", "i32 count", "i64 count", "finish(this.h)", "close(this.h)", "@depends_on(db) ", "").Replace(source)
	after := writeWorkspaceSessionFixture(t, candidate)
	args := []string{"ownership-diff", before, after, "--ffi", "--json"}
	code, out, diag := runForTest(args, after)
	var r struct {
		Schema  string
		Changes []ffiChange
	}
	if code != 1 || diag != "" || json.Unmarshal([]byte(out), &r) != nil || r.Schema != "fairyc.ffi-diff/v1" || len(r.Changes) != 4 {
		t.Fatal(code, out, diag)
	}
	expected := map[string][2]string{"parameter[0]": {"borrow", "consume"}, "parent": {"DependsOn(0)", ""}, "cleanup": {"verified:finish", "verified:close"}}
	for i, c := range r.Changes {
		if c.Action == "" || i > 0 && c.Symbol < r.Changes[i-1].Symbol {
			t.Fatal(c)
		}
		if c.Field == "c-signature" {
			if !strings.Contains(c.Before, "32") || !strings.Contains(c.After, "64") {
				t.Fatal(c)
			}
		} else if pair, ok := expected[c.Field]; !ok || pair != [2]string{c.Before, c.After} {
			t.Fatal(c)
		} else {
			delete(expected, c.Field)
		}
	}
	if len(expected) > 0 {
		t.Fatal(expected)
	}
	args[2] = before
	if code, out, _ := runForTest(args, after); code != 0 || !strings.Contains(out, `"changes":[]`) {
		t.Fatal(code, out)
	}
	writeWorkspaceFile(t, before, "src/main.fy", "module main;fn i32 main(){return missing;}")
	if code, out, _ := runForTest(args, after); code != ExitPackageFailure || out != "" {
		t.Fatal(code, out)
	}
}
