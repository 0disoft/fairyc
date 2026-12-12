package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFFICheckAdapter(t *testing.T) {
	root := sqliteFixture(t)
	args := []string{"ffi-check", "sqlite", "--header", "native/sqlite_adapter.h"}
	path := filepath.Join(root, "fairy.lock")
	before := readSourceFixture(t, root, "fairy.lock")
	header := string(readSourceFixture(t, root, args[3]))
	if code, out, diag := runForTest(args, root); code != 0 || out != "ffi-check ok: sqlite (5 declarations)\n" || diag != "" {
		t.Fatal(code, out, diag)
	}
	for _, change := range [][2]string{
		{"void **output", "void *output"}, {"void *handle", "const void *handle"},
		{"int32_t demo_close", "void demo_close"}, {"demo_step", "other_step"},
		{"void *statement, int32_t *output", "void *statement"}, {"demo_close(void *handle)", "demo_close()"},
	} {
		writeWorkspaceFile(t, root, args[3], strings.Replace(header, change[0], change[1], 1))
		if code, out, diag := runForTest(args, root); code != ExitBuildFailure || out != "" || diag == "" {
			t.Fatalf("%v %d %s %s", change, code, out, diag)
		}
	}
	for _, bad := range [][]string{args[:1], args[:3], append(args, "--bad"), {"ffi-check", "sqlite", "--check", "test.h"}} {
		if code, _, _ := runForTest(bad, root); code != ExitInvalidInvocation {
			t.Fatal(bad, code)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatal("lock changed")
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatal("unexpected publication")
	}
}

func TestZlibResource(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join("..", "..", "examples", "zlib_resource")
	for _, path := range []string{"fairy.toml", "fairy.lock", "fairy.linux.json", "src/main.fy", "src/stream.fy", "native/zlib_adapter.c", "native/zlib_adapter.h"} {
		writeWorkspaceFile(t, root, path, string(readSourceFixture(t, src, path)))
	}
	for _, args := range [][]string{{"check", "--locked"}, {"ffi-check", "stream", "--header", "native/zlib_adapter.h"}, {"ffi-check", "main", "--header", "native/zlib_adapter.h"}, {"ffi-wrap", "stream"}} {
		if code, _, diag := runForTest(args, root); code != 0 {
			t.Fatalf("%v %d %s", args, code, diag)
		}
	}
	if os.Getenv("FAIRYC_TEST_ZLIB") != "1" {
		return
	}
	const want = `success result=7 acquired=1 ended=1 ok
init-error result=-10 acquired=0 ended=0 ok
data-error result=-20 acquired=1 ended=1 ok
early-return result=-30 acquired=1 ended=1 ok
explicit-close result=7 acquired=1 ended=1 ok
`
	for _, flags := range [][]string{nil, {"--release"}} {
		prepareNativeProfile(t, root, flags...)
		if code, out, diag := runForTest(append([]string{"run", "--locked"}, flags...), root); code != 0 || out != want || diag != "" {
			t.Fatal(code, out, diag)
		}
	}
}

func TestFFICheckRejectsUnreviewedInput(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource+"\n@ffi_unchecked unsafe extern C fn i32 external(ptr mut void handle);")
	writeWorkspaceFile(t, root, "api.h", "int external(void *handle);")
	args := []string{"ffi-check", "main", "--header", "api.h"}
	if code, out, diag := runForTest(args, root); code != ExitPackageFailure || out != "" || !strings.Contains(diag, "reviewed pointer ownership") {
		t.Fatal(code, out, diag)
	}
	writeWorkspaceFile(t, root, "src/main.fy", workspaceSessionRootSource+"\n@ffi_borrow(handle) unsafe extern C fn i32 external(ptr mut void handle);")
	writeWorkspaceFile(t, root, "api.h", "#include \"types.h\"\nstatus_t external(void *handle);")
	writeWorkspaceFile(t, root, "types.h", "#include <stdint.h>\ntypedef int32_t status_t;")
	if code, _, diag := runForTest(args, root); code != 0 {
		t.Fatal(code, diag)
	}
	writeWorkspaceFile(t, root, "api.h", strings.Repeat(" ", (4<<20)+1))
	if code, _, diag := runForTest(args, root); code != ExitPackageFailure || !strings.Contains(diag, "4 MiB") {
		t.Fatal(code, diag)
	}
}
