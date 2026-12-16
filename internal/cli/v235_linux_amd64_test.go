package cli

import (
	"strings"
	"testing"
)

func TestV235Memory(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
use std.memory as memory

test() -> i32 fails u32 {
    var a := try memory.aligned(65, 64)
    assert(memory.read(view a, 64) == 0)
    memory.write(edit a, 64, 42)
    assert(memory.read(view a, 64) == 42)
    return 42
}

main() -> i32 {
    result := test() catch err { return 1 }
    return result
}

@layout(C)
struct Pair {
 x: i32
 y: i32
}
`)
	if s := llvmCLI(t, root, "layout Pair --soa 4"); !strings.Contains(s, "x: [4]i32") {
		t.Fatal(s)
	}
	for _, k := range []string{"c", "native"} {
		llvmCLI(t, root, "build --release --backend "+k)
		runNativeV26(t, root, targetsV25()[0], 42)
	}
}
