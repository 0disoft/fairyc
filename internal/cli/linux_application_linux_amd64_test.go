package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxApplicationBuild(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
unsafe extern C fn i32 probe();
fn i32 answer(){return 40;}
fn i32 main(){return unsafe{probe()};}`)
	const manifest = `{"schema":"fairyc.linux-build/v1","sources":["native/probe.c"],"privateFunctions":["main::answer"]}`
	const bridge = `#define FY_PROJECT_PRIVATE_BINDINGS
#include "fy_bootstrap.h"
#include "local.h"
int32_t probe(void){return fy_private_fn_6d61696e3a3a616e73776572() + extra();}
`
	writeWorkspaceFile(t, root, "fairy.linux.json", manifest)
	writeWorkspaceFile(t, root, "native/probe.c", bridge)
	writeWorkspaceFile(t, root, "native/local.h", "static int extra(void){return 2;}\n")
	check := func(args []string, want int, diagnostic string) {
		t.Helper()
		code, out, err := runForTest(args, root)
		if code != want || (diagnostic == "" && err != "") || !strings.Contains(err, diagnostic) {
			t.Fatalf("%v: %d %q %q", args, code, out, err)
		}
	}
	check([]string{"check"}, ExitSuccess, "")
	check([]string{"prepare", "--all"}, ExitSuccess, "")
	check([]string{"run", "--locked"}, 42, "")
	check([]string{"build", "--release", "--locked"}, ExitSuccess, "")
	image := filepath.Join(root, "build", "app")
	before, err := os.ReadFile(image)
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, "fairy.linux.json", strings.Replace(manifest, "main::answer", "main::missing", 1))
	check([]string{"build", "--locked"}, ExitBuildFailure, "missing or unsupported private application function")
	writeWorkspaceFile(t, root, "fairy.linux.json", manifest)
	writeWorkspaceFile(t, root, "native/probe.c", "bad C syntax\n")
	check([]string{"build", "--locked"}, ExitBuildFailure, "compile native/probe.c")
	after, err := os.ReadFile(image)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed application build replaced executable", err)
	}

	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/probe.c"]}`)
	writeWorkspaceFile(t, root, "native/probe.c", "#include \"fy_bootstrap.h\"\nint32_t probe(void){return 45;}\n")
	check([]string{"prepare", "--release"}, ExitSuccess, "")
	check([]string{"run", "--release", "--locked"}, 45, "")
}
