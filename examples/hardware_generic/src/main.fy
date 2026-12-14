use storage as cells

const WIDTH: usize = 1 + 1

main() -> i32 {
    first := cells.Buffer[i32, WIDTH] { data: [20, 22] }
    second := cells.Buffer[i32, 2] { data: [5, 6] }
    assert(first.data[0] + first.data[1] == 42)
    assert(cells.twice@[WIDTH](second.data.len) == 4)
    a: vec[8, f32] = simd.splat(2.0)
    b: vec[8, f32] = simd.splat(3.0)
    result := a * b + a
    assert(simd.reduce_add(result) == 64.0)
    var counter := atomic.new(0)
    assert(atomic.fetch_add(edit counter, 42, relaxed) == 0)
    assert(atomic.load(view counter, acquire) == 42)
    return 0
}
