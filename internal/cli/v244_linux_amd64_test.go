package cli

import (
	"strings"
	"testing"
)

func TestV244Storage(t *testing.T) {
	root, _ := llvmProject(t)
	const source = `
use std.memory as memory
use std.search as scan

test() -> i32 fails u32 {
    var a := try memory.aligned(1048576, 64)
    memory.write(edit a, 1048575, 42)
    data := memory.bytes(view a)
    assert(scan.find(data, 42) == 1048575)
    var b := try memory.buffer()
    assert(try memory.append(edit b, 42) == 1)
    assert(try memory.resize(edit b, 4097) == 4097)
    v := memory.contents(view b)
    assert(v[0] == 42 && v[4096] == 0)
    memory.clear(edit b)
    return 42
}

main() -> i32 {
    n := test() catch err { return 1 }
    return n
}
`
	writeV26(t, root, "src/main.fy", source)
	for _, k := range []string{"c", "native"} {
		llvmCLI(t, root, "check --backend "+k)
		llvmCLI(t, root, "build --backend "+k+" --release")
		runNativeV26(t, root, targetsV25()[0], 42)
	}
	writeV26(t, root, "src/main.fy", strings.Replace(source, "assert(v[0]", "memory.clear(edit b)\n    assert(v[0]", 1))
	if code, _, diag := runForTest([]string{"check"}, root); code == 0 || !strings.Contains(diag, "E2101") {
		t.Fatal(code, diag)
	}
}
