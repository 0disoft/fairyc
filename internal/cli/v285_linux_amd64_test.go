package cli

import (
	"strings"
	"testing"
)

func TestV285ConditionalRelease(t *testing.T) {
	root, _ := llvmProject(t)
	src := `
@ffi_consume_success(handle)
extern C stop(handle: *void) -> i32
@ffi_consume(handle)
extern C release(handle: *void)
resource Session {
    handle: *void
    drop {
        if self.handle != null {
            rc := unsafe { stop(self.handle) }
            copy := rc
            success := copy == 0
            if !success { unsafe { release(self.handle) } }
        }
    }
}
main() -> i32 { return 42 }
`
	writeV26(t, root, "src/main.fy", src)
	llvmCLI(t, root, "check")
	writeV26(t, root, "src/main.fy", strings.Replace(src, "!success", "success", 1))
	if rc, _, msg := runForTest([]string{"check"}, root); rc == 0 || !strings.Contains(msg, "duplicate") {
		t.Fatal(rc, msg)
	}
}
