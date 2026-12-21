package cli

import (
	"strings"
	"testing"
)

func TestRV64KernelBoundary(t *testing.T) {
	args := strings.Fields("experimental build-kernel --board rv64-virt")
	for _, decl := range []string{"board_bad() -> usize", "board_hart() -> i32"} {
		name, _, _ := strings.Cut(decl, "(")
		root := executionProject(t, "", "extern C "+decl+"\nmain() -> i32 {\n    x := unsafe { "+name+"() }\n    assert(x == 0)\n    return 0\n}\n")
		if c, out, msg := runForTest(args, root); c == 0 || !strings.Contains(msg, "rv64-virt only admits") {
			t.Fatalf("%s: %d %s %s", name, c, out, msg)
		}
	}
	root := boundaryProject(t, "v3")
	if c, out, msg := runForTest(args, root); c == 0 || !strings.Contains(msg, "requires fairyc-language/24") {
		t.Fatalf("%d %s %s", c, out, msg)
	}
}
