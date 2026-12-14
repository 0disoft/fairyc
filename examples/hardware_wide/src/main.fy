@cpu(avx512bw)
specialized(x: vec[64, u8]) -> vec[64, u8] {
    return x + x
}

twice(x: vec[64, u8]) -> vec[64, u8] {
    if cpu.has(avx512bw) {
        assert(cpu.has(avx512f))
        return specialized(x)
    }
    return x + x
}

main() -> i32 {
    a: vec[64, u8] = simd.splat(3)
    b := twice(a)
    assert(simd.extract(b, 63) == 6)
    assert(simd.extract(b, 64) == 0)
    assert(simd.reduce_add(b) == 128)
    c: vec[16, u32] = simd.splat(7)
    assert(simd.reduce_add(c) == 112)
    d: vec[16, i32] = simd.splat(2)
    assert(simd.extract(d * d, 15) == 4)
    v: vec[16, f32] = simd.splat(2.0)
    assert(simd.reduce_add(v * v) == 64.0)
    w: vec[8, f64] = simd.splat(1.25)
    assert(simd.reduce_add(simd.select(simd.equal(w, w), w, w + w)) == 10.0)
    return 42
}
