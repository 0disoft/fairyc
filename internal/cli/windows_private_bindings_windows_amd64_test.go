package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsPrivateApplicationBindings(t *testing.T) {
	const source = `module main;
resource Number { i32 value; cleanup {} }
@ffi_borrow(value)
unsafe extern C fn i32 bridge(ptr void value);
fn i32 decode(ref Number n){return n.value;}
fn i32 main(){let Number n=Number{.value=41};return unsafe{bridge(ref n as ptr void)};}`
	root := writeWorkspaceSessionFixture(t, source)
	configure := func(names string) {
		t.Helper()
		writeWorkspaceFile(t, root, "fairy.windows.json", fmt.Sprintf(`{"schema":"fairyc.windows-build/v1","subsystem":"console","sources":["bridge.c"],"privateFunctions":[%s]}`, names))
	}
	configure(`"main::decode"`)
	writeWorkspaceFile(t, root, "bridge.c", fmt.Sprintf(`#define FY_PROJECT_PRIVATE_BINDINGS
#include "fy_project.h"
int32_t bridge(const void *value){
    const fy_private_type_%x *number = value;
    return fy_private_fn_%x(number);
}
`, "main::Number", "main::decode"))
	check := func(args []string, want int, wantDiagnostic string) {
		t.Helper()
		code, out, diagnostic := runForTest(args, root)
		if code != want || (wantDiagnostic == "" && diagnostic != "") || !strings.Contains(diagnostic, wantDiagnostic) {
			t.Fatalf("%v: %d %q %q", args, code, out, diagnostic)
		}
	}
	check([]string{"check"}, ExitSuccess, "")
	lockTestWorkspace(t, root)
	checkProofSources(t, root)
	check([]string{"run"}, 41, "")

	// Reorder the retained functions without changing the C companion.
	writeWorkspaceFile(t, root, "src/earlier.fy", "module earlier;pub fn i32 another(){return 1;}\n")
	updated := strings.Replace(source, "module main;", "module main;import earlier as earlier;", 1)
	updated = strings.Replace(updated, "bridge(ref n as ptr void)};", "bridge(ref n as ptr void)}+earlier::another();", 1)
	writeWorkspaceFile(t, root, "src/main.fy", updated)
	check([]string{"check"}, ExitSuccess, "")
	lockTestWorkspace(t, root)
	checkProofSources(t, root)
	check([]string{"run", "--release"}, 42, "")
	check([]string{"build", "--release"}, ExitSuccess, "")
	image := filepath.Join(root, "build", "app.exe")
	before, err := os.ReadFile(image)
	if err != nil {
		t.Fatal(err)
	}
	configure(`"main::absent"`)
	check([]string{"build"}, ExitBuildFailure, "missing or unsupported private application function")
	configure(`"main::decode","main::decode"`)
	check([]string{"build"}, ExitBuildFailure, "invalid/duplicate private Windows function")
	configure(`"main::decode"`)
	writeWorkspaceFile(t, root, "bridge.c", "invalid C code\n")
	check([]string{"build"}, ExitBuildFailure, "compile")
	after, err := os.ReadFile(image)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed application build replaced executable", err)
	}
}
