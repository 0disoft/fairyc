use std.memory as m
use std.numeric as n
fill(a: edit []f32) {
    for i in 0..a.len { a[i] = 2.0 }
}
measure() -> result[i32, u32] {
    var a := try m.aligned_f32(262144)
    fill(m.edit_f32(edit a))
    v := m.view_f32(view a)
    x := try n.dot_f32(v, v)
    assert(x == 1048576.0 && n.sum_f32(v) == 524288.0)
    return .ok(0)
}
main() -> i32 {
    code := measure() catch err { return 1 }
    return code
}
