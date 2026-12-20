package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestV32ParentDropOrder(t *testing.T) {
	root, dep := pathWorkspace(t)
	factory := strings.Replace(pathFactory, "drop {}", "drop { unsafe { record(self.n) } }", 1)
	factory = strings.Replace(factory, "drop {}", "drop { unsafe { record(3) } }", 1) + `
extern C record(n: i32)
@ffi_release(dispose)
@ffi_out_owned(output)
extern C acquire(n: i32, output: **void) -> i32
@ffi_consume_success(p)
extern C dispose(p: *void) -> i32
`
	writeWorkspaceFile(t, dep, "src/api.fy", factory)
	writeWorkspaceFile(t, root, "handles.h", llvmCLI(t, dep, "ffi-wrap api --results"))
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["trace.c"]}`)
	writeWorkspaceFile(t, root, "trace.c", `#include "handles.h"
static int trace, live;
int32_t acquire(int32_t n, void **output) {
    if (live) abort();
    live = n;
    *output = &live;
    return 0;
}
int32_t dispose(void *p) {
    if (p != &live || !live) abort();
    trace = trace * 10 + live;
    live = 0;
    return 0;
}
void record(int32_t n) {
    fairyc_result_acquire a = fairyc_acquire_acquire(n);
    if (a.status || !a.owner.handle) abort();
    fairyc_result_acquire end = fairyc_release_acquire(&a.owner);
    if (end.status || end.owner.handle || a.owner.handle) abort();
}
int32_t events(void) { return trace; }
`)
	client := strings.NewReplacer("main()", "run(flag: bool)", "view b, true", "view b, flag").Replace(pathClient) + `
extern C events() -> i32
main() -> i32 {
    if (run(true) != 1) { return 1 }
    if (run(false) != 2) { return 2 }
    if (unsafe { events() } != 231132) { return 3 }
    return 0
}
`
	putBoundary(t, root, client)
	for _, backend := range []string{"c", "native"} {
		llvmCLI(t, root, "build --release --backend "+backend)
		llvmStatus(t, filepath.Join(root, "build", "sample"), 0)
	}
}
