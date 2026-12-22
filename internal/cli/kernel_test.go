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

func TestRV64FrameLifetime(t *testing.T) {
	src, err := os.ReadFile("../../examples/sv39/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	original := string(src)
	for _, tc := range []struct{ name, find, replace, diag string }{
		{"live mapping", "previous := rw.handle", "release(move a)\n    previous := rw.handle", "E1110"},
		{"double unmap", "unmap(move rw)", "unmap(move rw)\n    unmap(move rw)", "E1101"},
		{"double release", "release(move a)", "release(move a)\n    release(move a)", "E1101"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := executionProject(t, "", original)
			if c, out, msg := runForTest([]string{"check"}, root); c != 0 {
				t.Fatal(c, out, msg)
			}
			putBoundary(t, root, strings.Replace(original, tc.find, tc.replace, 1))
			if c, out, msg := runForTest(strings.Fields("experimental build-kernel --board rv64-virt --sv39"), root); c == 0 || !strings.Contains(msg, tc.diag) {
				t.Fatal(c, out, msg)
			}
		})
	}
}

func TestPageBoardContracts(t *testing.T) {
	for _, tc := range []struct{ opts, source, want string }{
		{"rv64-virt --timer-irq --sv39", "", "requires main::timer_event"},
		{"rv64-virt --irq-metrics --timer-irq", "", "requires --timer-irq and --sv39"},
		{"rv64-virt --irq-metrics --sv39", "", "requires --timer-irq and --sv39"},
		{"x86_64-limine --timer-irq --sv39 --irq-metrics", "", "require rv64-virt"},
		{"x86_64-limine --sv39", "", "require rv64-virt"},
		{"x86_64-limine --timer-irq", "", "require rv64-virt"},
		{"x86_64-limine", "", "requires board_protect"},
		{"x86_64-limine", "extern C board_protect(x: i32) -> i32\n", "only admits board_protect"},
		{"rv64-virt", "extern C board_take(index: usize) -> usize\n", "registered board signatures"},
		{"rv64-virt --sv39", "extern C board_attach(x: usize) -> usize\n", "registered board signatures"},
		{"rv64-virt --sv39", "resource Pair {\n    a: usize\n    b: usize\n    drop {}\n}\n", "one usize"},
	} {
		root := executionProject(t, "", tc.source+"main() -> i32 {return 0}\n")
		if c, out, msg := runForTest(strings.Fields("experimental build-kernel --board "+tc.opts), root); c == 0 || !strings.Contains(msg, tc.want) {
			t.Fatalf("%s %s: %d %s %s", tc.opts, tc.source, c, out, msg)
		}
	}
}

func TestRV64MixedContracts(t *testing.T) {
	src, err := os.ReadFile("../../examples/rv64_mixed/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile("../../examples/rv64_mixed/fairy.toml")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, from, to, diag string }{
		{"live mapping", "old_mapping := rw.handle", "release(move a)\n    old_mapping := rw.handle", "E1110"},
		{"double detach", "unmap(move rw)", "unmap(move rw)\n    unmap(move rw)", "E1101"},
		{"IRQ allocation", "export timer_event", "@effects(alloc)\nexport timer_event", "kernel.irq: alloc via"},
		{"IRQ wait", "export timer_event", "@effects(wait)\nexport timer_event", "kernel.irq: wait via"},
		{"IRQ board call", "count := q[0]", "assert(unsafe { board_timer_wait() } == 1)\n    count := q[0]", "kernel.irq: unknown via"},
		{"IRQ workers", "count := q[0]", "parallel {\n        spawn read_tick(view tick)\n    }\n    count := q[0]", "kernel.irq: wait via"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(string(src), tc.from, tc.to, 1)
			if tc.name == "IRQ workers" {
				body += "\nread_tick(value: view usize) {}\n"
			}
			root := executionProject(t, "", body)
			if err := os.WriteFile(filepath.Join(root, "fairy.toml"), manifest, 0600); err != nil {
				t.Fatal(err)
			}
			c, out, msg := runForTest(strings.Fields("experimental build-kernel --board rv64-virt --sv39 --timer-irq"), root)
			if c == 0 || !strings.Contains(msg, tc.diag) {
				t.Fatalf("%d %s %s", c, out, msg)
			}
		})
	}
}
