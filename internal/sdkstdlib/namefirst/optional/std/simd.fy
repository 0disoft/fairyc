/// Active bytes for one scalable chunk, including the last partial chunk.
export chunk_len(remaining: usize) -> usize {
    width := simd.lanes_u8()
    if remaining < width { return remaining }
    return width
}

export brighten(data: edit []u8, amount: u8) {
    simd.add_sat_bytes(data, amount)
}

export darken(data: edit []u8, amount: u8) {
    delta: vec[32, u8] = simd.splat(amount)
    var i: usize = 0
    for i < data.len {
        v := simd.read_u8x32(data, i)
        simd.write_u8x32(data, i, simd.sub_sat(v, delta))
        if data.len - i <= 32 { break }
        i += 32
    }
}

export equal(a: view []u8, b: view []u8) -> bool {
    if a.len != b.len { return false }
    var i: usize = 0
    for i < a.len {
        x := simd.read_u8x32(a, i)
        y := simd.read_u8x32(b, i)
        if simd.mask_bits(simd.equal(x, y)) != 4294967295 { return false }
        if a.len - i <= 32 { break }
        i += 32
    }
    return true
}
