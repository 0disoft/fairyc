@cpu(avx2)
fast_x86(data: view []u8) -> usize {
    return simd.sum(data)
}

@cpu(rvv)
fast_rv(data: view []u8) -> usize {
    return simd.sum(data)
}

export sum(data: view []u8) -> usize {
    cpu.prefetch(data, 0)
    cpu.prefetch(data, cpu.cache_line())
    assert(!cpu.aligned(data, 3))
    if cpu.has(avx2) {
        return fast_x86(data)
    }
    if cpu.has(rvv) {
        return fast_rv(data)
    }
    return simd.sum(data)
}

export lanes() -> i32 {
    wide: vec[8, u32] = simd.splat_u32x8(13)
    assert(simd.extract(simd.mul(wide, wide), 7) == 169)
    a: vec[4, i32] = simd.splat_i32x4(20)
    b := simd.add(a, a)
    return simd.extract(b, 3)
}

export counter() {
    var value: u32 = 0
    unsafe {
        p := edit value as *u32
        atomic.store(p, 40, release)
        assert(atomic.fetch_add(p, 2, acq_rel) == 40)
        assert(atomic.load(p, acquire) == 42)
        assert(atomic.compare_exchange(p, 42, 7, seq_cst, acquire))
        assert(atomic.exchange(p, 10, relaxed) == 7)
        atomic.fence(seq_cst)
    }
}

main() {
    data: [5]u8 = [1, 2, 3, 4, 32]
    assert(sum(view data) == 42)
    assert(thread.sum(view data) == 42)
    assert(lanes() == 40)
    counter()
}
