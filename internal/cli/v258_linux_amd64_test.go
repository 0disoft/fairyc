package cli

import "testing"

func TestV258Typed(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
use std.memory as m
test() -> result[i32, u32] {
    var a := try m.aligned_f32(3)
    var b := try m.aligned_f32(5)
    fill(m.edit_f32(edit a))
    x := simd.read_f32x4(m.view_f32(view a), 0)
    simd.write_f32x4(m.edit_f32(edit b), 1, x)
    v := m.view_f32(view b)
    assert(v.len == 5 && v[3] == 42.0 && v[4] == 0.0)
    var c := try m.aligned_f64(1)
    var d := try m.aligned_i32(1)
    var e := try m.aligned_u32(1)
    y := simd.read_f64x2(m.view_f64(view c), 0)
    simd.write_f64x2(m.edit_f64(edit c), 0, y)
    assert(m.view_f64(view c)[0] == 0.0)
    assert(m.view_i32(view d)[0] == 0 && m.view_u32(view e)[0] == 0)
    return .ok(42)
}
fill(a: edit []f32) { a[2] = 42.0 }
main() -> i32 {
    result := test() catch err { return 1 }
    return result
}
`)
	for _, k := range []string{"c", "native"} {
		llvmCLI(t, root, "check --backend "+k)
		llvmCLI(t, root, "build --backend "+k+" --release")
		runNativeV26(t, root, targetsV25()[0], 42)
	}
}
