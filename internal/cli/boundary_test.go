package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func boundaryProject(t *testing.T, version string) string {
	t.Helper()
	parent := t.TempDir()
	if code, _, diag := runForTest([]string{"new", "sample", "--uid", "example.sample", "--template", version}, parent); code != 0 {
		t.Fatal(diag)
	}
	return filepath.Join(parent, "sample")
}
func putBoundary(t *testing.T, root, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "src/main.fy"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
}

const indirectFFI = `@ffi_unchecked
extern C read_int(x: *i32) -> i32
helper(x: *i32) -> i32 { return unsafe { read_int(x) } }
export public_read(x: *i32) -> i32 { return helper(x) }
main() -> i32 { return 0 }
`

func TestV3Boundary(t *testing.T) {
	root := boundaryProject(t, "v3")
	for _, tc := range []struct{ src, why string }{
		{indirectFFI, "public_read reaches read_int: unchecked"},
		{`@ffi_consume(p)
extern C dispose(p: *void)
export discard_handle(p: *void) {unsafe {dispose(p)}}
main() -> i32 {return 0}
`, "unproven handle transfer"},
		{strings.Replace(indirectFFI, "export public_read", "export unsafe public_read", 1), ""},
		{strings.Replace(indirectFFI, "@ffi_unchecked", "@ffi_borrow(x)", 1), ""},
		{strings.Replace(indirectFFI, "@ffi_unchecked", "@ffi_retain(x)", 1), "unbounded retention"},
	} {
		putBoundary(t, root, tc.src)
		code, _, diag := runForTest([]string{"check"}, root)
		if (code == 0) != (tc.why == "") || !strings.Contains(diag, tc.why) {
			t.Fatal(tc.src, code, diag)
		}
	}
}

const handlePair = `@ffi_release(dispose)
@ffi_owned(Result)
extern C acquire() -> *void
@ffi_consume(p)
extern C dispose(p: *void)
@ffi_consume(p)
extern C other(p: *void)
export use_handle() {
    p := unsafe { acquire() }
    unsafe { dispose(p) }
}
main() -> i32 { return 0 }
`

func TestV3Release(t *testing.T) {
	root := boundaryProject(t, "v3")
	for _, src := range []string{
		strings.Replace(handlePair, "unsafe { dispose", "unsafe { other", 1),
		strings.Replace(handlePair, "@ffi_release(dispose)", "", 1),
		strings.Replace(handlePair, "@ffi_release(dispose)", "@ffi_release(acquire)", 1),
	} {
		putBoundary(t, root, src)
		if code, _, _ := runForTest([]string{"check"}, root); code == 0 {
			t.Fatal(src)
		}
	}
	putBoundary(t, root, handlePair)
	code, out, diag := runForTest([]string{"ownership-diff", "--contracts", "."}, root)
	var r boundaryReport
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || r.Schema != "fairyc.ownership-review/v2" || !strings.HasPrefix(r.Interfaces[r.Root], "fyif7-sha256-") || !strings.Contains(out, `"release":"dispose"`) {
		t.Fatal(out, diag)
	}
	other := boundaryProject(t, "v3")
	// Change only the formal parameter names, keeping call-site bindings intact.
	putBoundary(t, other, strings.NewReplacer("consume(p)", "consume(handle)", "(p:", "(handle:").Replace(handlePair))
	cmd := []string{"ownership-diff", "--contracts", root, other}
	if code, out, diag := runForTest(cmd, root); code != 0 || !strings.Contains(out, `"changedPackages":[]`) {
		t.Fatal(out, diag)
	}
	putBoundary(t, other, strings.NewReplacer("release(dispose)", "release(other)", "unsafe { dispose", "unsafe { other").Replace(handlePair))
	if code, out, diag := runForTest(cmd, root); code != 1 || !strings.Contains(out, `"changedPackages":["example.sample"]`) {
		t.Fatal(out, diag)
	}
}
func TestV3Migration(t *testing.T) {
	root := boundaryProject(t, "v2")
	cmd := []string{"migrate", "--from", "2", "--to", "3", "--write"}
	if code, _, _ := runForTest([]string{"ownership-diff", "--contracts", "."}, root); code == 0 {
		t.Fatal("accepted legacy evidence")
	}
	if code, _, diag := runForTest(cmd, root); code != 0 {
		t.Fatal(diag)
	}
	data, err := os.ReadFile(filepath.Join(root, ".fairyc-v2-backup", "fairy.toml"))
	if err != nil || !strings.Contains(string(data), "fairyc-language/22") {
		t.Fatal(err, string(data))
	}
	if code, _, diag := runForTest([]string{"test", "--locked"}, root); code != 0 {
		t.Fatal(diag)
	}
	root = boundaryProject(t, "v2")
	putBoundary(t, root, indirectFFI)
	if code, _, diag := runForTest([]string{"check"}, root); code != 0 {
		t.Fatal(diag)
	}
	if code, _, _ := runForTest(cmd, root); code == 0 {
		t.Fatal("unsafe migration")
	}
	data, err = os.ReadFile(filepath.Join(root, "fairy.toml"))
	if err != nil || !strings.Contains(string(data), "fairyc-language/22") {
		t.Fatal(err, string(data))
	}
}
