struct Point {
    x: f32
}
read(a: view []f32, i: usize) -> f32 { return a[i] }
write(a: edit []f32, i: usize, v: f32) { a[i] = v }
export sample(index: u32, value: f32) -> f32 {
    var p := Point { x: 1.0 }
    p.x = value
    var positions: [3]f32 = [1.25, -0.0, 3.5]
    positions[1] = p.x
    var saved: f32 = positions[1]
    positions[1] = -0.0
    write(edit positions, 1, saved)
    return read(view positions, index as usize)
}
main() -> i32 {
    assert(sample(0, 6.25) == 1.25)
    assert(sample(1, 6.25) == 6.25)
    assert(sample(2, 6.25) == 3.5)
    return 0
}
