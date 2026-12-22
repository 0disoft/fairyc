package cli

import (
	"os"
	"path/filepath"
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

func TestRV64TimerBoundary(t *testing.T) {
	const base = "experimental build-kernel --board rv64-virt"
	const main = "\nmain() -> i32 { return 0 }\n"
	const event = "export timer_event(q: edit []usize, tick: usize) -> i32 {return 0}"
	for _, tc := range []struct {
		name, source, want string
		profile, irq       bool
	}{
		{"missing", "", "requires main::timer_event", false, true},
		{"unbound", event, "expected kernel.irq", false, true},
		{"readonly", strings.Replace(event, "edit", "view", 1), "expected kernel.irq", true, true},
		{"wrong-width", strings.Replace(event, "tick: usize", "tick: i32", 1), "expected kernel.irq", true, true},
		{"polling", "extern C board_timer_wait() -> i32\nexport run() -> i32 { return unsafe {board_timer_wait()} }", "registered board signatures", false, false},
		{"write", "extern C board_write(h: usize, v: usize) -> i32\nexport run() -> i32 { return unsafe {board_write(2,1)} }", "registered board signatures", false, false},
		{"ffi", "extern C board_pop() -> i32\n" + strings.Replace(event, "return 0", "return unsafe {board_pop()}", 1), "unknown", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := executionProject(t, "", tc.source+main)
			if tc.profile {
				path := filepath.Join(root, "fairy.toml")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(path, append(data, []byte("\n[execution]\n\"main::timer_event\" = \"kernel.irq\"\n")...), 0600); err != nil {
					t.Fatal(err)
				}
			}
			args := strings.Fields(base)
			if tc.irq {
				args = append(args, "--timer-irq")
			}
			if c, out, msg := runForTest(args, root); c == 0 || !strings.Contains(msg, tc.want) {
				t.Fatal(c, out, msg)
			}
		})
	}
}
