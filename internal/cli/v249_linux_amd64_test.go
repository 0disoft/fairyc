package cli

import "testing"

func TestV249SDK(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
use std.bytes as bytes
use std.memory as memory
use std.numeric as numeric
use std.search as search
use std.simd as lanes

main() -> i32 {
    little := bytes.read_u32_le(b"xABCD", 1) catch err { return 1 }
    big := bytes.read_u32_be(b"xABCD", 1) catch err { return 2 }
    assert(little == 1145258561 && big == 1094861636)
    assert(!bytes.read_u32_le(b"abc", 18446744073709551615).is_ok)
    var a: [4]u8 = [0, 0, 0, 0]
    memory.fill(edit a, 42)
    assert(memory.copy(edit a, b"ab") == 2)
    memory.move_within(edit a, 1, 0, 3)
    assert(lanes.equal(view a, b"aab*"))
    assert(search.pattern(view a, b"ab") == 1)
    assert(search.pattern(view a, b"b**") == 4)
    assert(search.either(view a, 98, 42) == 2)
    assert(search.count(view a, 97) == 2)
    lanes.darken(edit a, 50)
    assert(a[3] == 0)
    v: [2]i32 = [1, 2]
    w: [2]i32 = [2, 20]
    d := numeric.dot_i32(view v, view w) catch err { return 1 }
    return d
}
`)
	for _, k := range []string{"c", "native"} {
		llvmCLI(t, root, "check --backend "+k)
		llvmCLI(t, root, "build --backend "+k+" --release")
		runNativeV26(t, root, targetsV25()[0], 42)
	}
}
