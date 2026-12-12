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
