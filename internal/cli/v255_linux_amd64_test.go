package cli

import (
	"strings"
	"testing"
)

func TestV255Matcher(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
use std.matcher as m
use std.memory as memory
main() -> i32 {
    var a: m.Matcher = switch (m.compile(b"aba", true)) {
        case .ok(value) : { move value }
        case .err(_) : { return 1 }
    }
    assert(m.feed(edit a, b"aaB") == 0)
    assert(m.feed(edit a, b"ABA") == 2)
    m.reset(edit a)
    assert(m.feed(edit a, b"ba") == 0)
    return 42
}
`)
	if deps := llvmCLI(t, root, "inspect --dependencies --json"); !strings.Contains(deps, `"module":"std::matcher","direct":true`) || !strings.Contains(deps, `"runtime":"malloc, free"`) {
		t.Fatal(deps)
	}
	if ir := llvmCLI(t, root, "emit --ir"); !strings.Contains(ir, "@malloc(") || strings.Contains(ir, "@aligned_alloc(") {
		t.Fatal(ir)
	}
	for _, k := range []string{"c", "native"} {
		llvmCLI(t, root, "check --backend "+k)
		llvmCLI(t, root, "build --backend "+k+" --release")
		runNativeV26(t, root, targetsV25()[0], 42)
	}
}
