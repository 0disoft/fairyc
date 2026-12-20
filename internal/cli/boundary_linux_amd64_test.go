package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV3NativeRelease(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, strings.Replace(handlePair, "main() -> i32 { return 0 }", `extern C count_closed() -> i32
main() -> i32 {
    use_handle()
    assert(unsafe { count_closed() } == 1)
    return 0
}`, 1))
	for name, data := range map[string]string{
		"fairy.linux.json": `{"schema":"fairyc.linux-build/v1","sources":["bridge.c"]}`,
		"bridge.c": `#include <stdlib.h>
#include <stdint.h>
static int live, closed;
void *acquire(void) { if (live) abort(); live = 1; return &live; }
void dispose(void *p) { if (!live || p != &live) abort(); live = 0; closed++; }
void other(void *p) { (void)p; abort(); }
int32_t count_closed(void) { return closed; }
`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, cmd := range []string{"build --release", "build --release --backend native --cache", "build --release --backend native --cache"} {
		llvmCLI(t, root, cmd)
		llvmStatus(t, filepath.Join(root, "build", "sample"), 0)
	}
}

func TestV3SDKTrust(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, `use std.memory as memory
main() -> i32 {
    var buffer: memory.Aligned = switch (memory.aligned(65536, 64)) {
        case .ok(value) : { move value }
        case .err(_) : { return 1 }
    }
    return 0
}`)
	llvmCLI(t, root, "lock")
	llvmCLI(t, root, "check --locked")
	out := llvmCLI(t, root, "ownership-diff --contracts .")
	for _, item := range []string{`"sdkSource":"fysrc1-sha256-`, `"source":"sdk-assumption"`, `"release":"free"`} {
		if !strings.Contains(out, item) {
			t.Fatal(out)
		}
	}
}
