package cli

import "testing"

func TestV264SDK(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `use std.search as s
use std.memory as m
use std.numeric as n
test() -> result[i32, u32] {
    var a := try m.aligned_f32(5)
    fill(m.edit_f32(edit a))
    v := m.view_f32(view a)
    x := try n.dot_f32(v, v)
    assert(n.sum_f32(v) == 3.0 && x == 9.0)
    return .ok(42)
}
fill(a: edit []f32) { a[1] = 3.0 }
main() -> i32 {
    assert(s.pattern(b"aaaaaaaaab", b"aaaaaaab") == 2)
    assert(s.pattern(b"zababababab", b"abababab") == 1)
    r := test() catch err { return 1 }
    return r
}
`)
	for _, k := range []string{"c", "native"} {
		llvmCLI(t, root, "build --release --backend "+k)
		runNativeV26(t, root, targetsV25()[0], 42)
	}
}
