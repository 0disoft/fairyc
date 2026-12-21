//go:build (linux || windows) && amd64

package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestV31HandleTransitions(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, acquisitionModule)
	code, header, msg := runForTest([]string{"ffi-wrap", "main", "--results"}, root)
	if code != 0 {
		t.Fatal(msg)
	}
	const probe = `
static int db, statement, closes, finishes;
int32_t open_db(int32_t mode, void **p) {
    if (*p) abort();
    if (mode != 2) *p = &db;
    return mode;
}
int32_t close_db(void *p) {
    if (p != &db) abort();
    return ++closes == 1 ? 7 : 0;
}
int32_t prepare_stmt(void **p, void *parent) {
    if (*p) abort();
    if (parent == NULL) return 3;
    *p = &statement;
    return 0;
}
int32_t finish(void *p) {
    if (p != &statement) abort();
    ++finishes;
    return 9;
}
int main(void) {
    fairyc_result_open_db empty = fairyc_acquire_open_db(2);
    if (empty.status != 2 || empty.owner.handle) return 1;
    fairyc_result_open_db a = fairyc_acquire_open_db(1);
    if (a.status != 1 || a.owner.handle != &db) return 2;
    fairyc_result_open_db b = fairyc_release_open_db(&a.owner);
    if (b.status != 7 || a.owner.handle || b.owner.handle != &db || closes != 1) return 3;
    fairyc_result_prepare_stmt s = fairyc_acquire_prepare_stmt(NULL);
    if (s.status != 3 || s.owner.handle) return 4;
    s = fairyc_acquire_prepare_stmt(b.owner.handle);
    if (s.status || s.owner.handle != &statement) return 5;
    fairyc_result_prepare_stmt done = fairyc_release_prepare_stmt(&s.owner);
    if (done.status != 9 || s.owner.handle || done.owner.handle || finishes != 1) return 6;
    fairyc_result_open_db end = fairyc_release_open_db(&b.owner);
    if (end.status || end.owner.handle || b.owner.handle || closes != 2) return 7;
    return 0;
}
`
	src := filepath.Join(root, "probe.c")
	if err := os.WriteFile(src, []byte(header+probe), 0600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		tc, err := cdriver.ResolveWindowsHostMSVC()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, tc.Path, "/nologo", "/std:c11", "/O2", "/W4", "/WX", "probe.c", "/Feprobe.exe")
		cmd.Dir, cmd.Env = root, tc.Environment
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", tc.Path, err, out)
		}
		runCXXCompiler(t, root, filepath.Join(root, "probe.exe"))
		return
	}
	for _, cc := range []string{"gcc", "clang"} {
		exe := filepath.Join(root, "probe-"+cc)
		if out, err := exec.CommandContext(t.Context(), cc, "-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", src, "-o", exe).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		if out, err := exec.CommandContext(t.Context(), exe).CombinedOutput(); err != nil {
			t.Fatal(cc, err, string(out))
		}
	}
}
