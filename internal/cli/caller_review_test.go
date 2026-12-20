package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/interfacereview"
)

func callerSnapshot(t *testing.T, root string) string {
	t.Helper()
	c, out, msg := runForTest([]string{"ownership-diff", "--callers", "."}, root)
	if c != 0 || msg != "" {
		t.Fatalf("capture %d %s", c, msg)
	}
	return out
}
func callerDiff(t *testing.T, old, next, want string) interfacereview.CallerReport {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "old.json", old)
	writeWorkspaceFile(t, root, "next.json", next)
	c, out, msg := runForTest([]string{"ownership-diff", "--callers", "old.json", "next.json"}, root)
	var report interfacereview.CallerReport
	exit := 1
	if want == "compatible" {
		exit = 0
	}
	if c != exit || msg != "" || json.Unmarshal([]byte(out), &report) != nil || report.Schema != "fairyc.caller-compatibility/v1" || report.Status != want {
		t.Fatalf("%d %s %s", c, out, msg)
	}
	return report
}
func TestV33ForeignCallers(t *testing.T) {
	root := boundaryProject(t, "v3")
	src := `@ffi_consume_success(p)
extern C dispose(p: *void) -> i32
main() -> i32 {
    p: *void = null
    return unsafe { dispose(p) }
}
`
	capture := func(source string) string { putBoundary(t, root, source); return callerSnapshot(t, root) }
	old := capture(src)
	renamed := capture(strings.NewReplacer("success(p)", "success(arg)", "dispose(p:", "dispose(arg:").Replace(src))
	changed := capture(strings.Replace(src, "consume_success", "consume", 1))
	unchecked := capture(strings.Replace(src, "@ffi_consume_success(p)", "@ffi_unchecked", 1))
	abi := capture(strings.NewReplacer("p: *void", "p: *i32").Replace(src))
	if err := os.RemoveAll(filepath.Join(root, "src")); err != nil {
		t.Fatal(err)
	}
	callerDiff(t, old, renamed, "compatible")
	for _, pair := range [][2]string{{old, changed}, {changed, old}} {
		r := callerDiff(t, pair[0], pair[1], "incompatible")
		if len(r.Decisions) != 1 {
			t.Fatal(r)
		}
		d := r.Decisions[0]
		if d.Path != "dispose.parameter[0].status-nonzero" || d.Caller.Name != "main" || d.Before == d.After || d.Offset <= 0 || d.Source != "main.fy" {
			t.Fatal(d)
		}
	}
	for _, next := range []string{unchecked, abi, "{}", strings.Replace(old, "fyif7-", "fyif6-", 1), strings.Replace(old, `"offset":`, `"offset":4,"offset":`, 1)} {
		callerDiff(t, old, next, "manual")
	}
}
func TestV33CallerSpecificParents(t *testing.T) {
	root, dep := pathWorkspace(t)
	src := strings.NewReplacer("close(move a)", "", "close(move b)", "", "main()", "distinct()").Replace(pathClient)
	alias := strings.Replace(strings.SplitN(src, "distinct()", 2)[1], "view b, true", "view a, true", 1)
	putBoundary(t, root, src+"\nmain()"+alias)
	old := callerSnapshot(t, root)
	before := callerSnapshot(t, dep)
	writeWorkspaceFile(t, dep, "src/api.fy", strings.Replace(pathFactory, "path(ok, a)", "path(ok, b)", 1))
	next := callerSnapshot(t, dep)
	if err := os.RemoveAll(filepath.Join(root, "libs")); err != nil {
		t.Fatal(err)
	}
	callerDiff(t, old, before, "compatible")
	r := callerDiff(t, old, next, "incompatible")
	seen := map[string]bool{}
	for _, d := range r.Decisions {
		if d.Callee.Name != "choose" {
			if d.Status != "compatible" {
				t.Fatal(d)
			}
			continue
		}
		seen[d.Caller.Name] = true
		if d.Caller.Name == "distinct" && (d.Status != "incompatible" || d.Path != "result.ok" || d.Before != "[0]" || d.After != "[1]") {
			t.Fatal(d)
		}
		if d.Caller.Name == "main" && (d.Status != "compatible" || len(d.OwnerSlots) < 2 || d.OwnerSlots[0] != d.OwnerSlots[1]) {
			t.Fatal(d)
		}
	}
	if !seen["distinct"] || !seen["main"] {
		t.Fatal(r)
	}
}

func TestV33ReleaseThroughHelper(t *testing.T) {
	root, dep := pathWorkspace(t)
	putBoundary(t, root, `use api as api
main() -> i32 {
    api.run()
    return 0
}
`)
	src := strings.Replace(handlePair, "export use_handle()", "use_handle()", 1)
	src = strings.Replace(src, "main() -> i32 { return 0 }", "export run() { use_handle() }", 1)
	writeWorkspaceFile(t, dep, "src/api.fy", src)
	before := callerSnapshot(t, root)
	writeWorkspaceFile(t, dep, "src/api.fy", strings.NewReplacer("release(dispose)", "release(other)", "unsafe { dispose", "unsafe { other").Replace(src))
	r := callerDiff(t, before, callerSnapshot(t, dep), "incompatible")
	for _, d := range r.Decisions {
		if d.Callee.Name == "run" && d.Status == "incompatible" && d.Path == "acquire.result.always" && d.Before == "owned via dispose" && d.After == "owned via other" {
			return
		}
	}
	t.Fatal(r)
}
