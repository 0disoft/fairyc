/// First matching byte or the slice length. Padding never counts as input.
export find(data: view []u8, value: u8) -> usize {
    return find_impl(data, value)
}

@cpu(auto)
find_impl(data: view []u8, value: u8) -> usize {
    needle: vec[32, u8] = simd.splat(value)
    var i: usize = 0
    for data.len - i >= 32 {
        chunk := simd.read_u8x32(data, i)
        var hits := simd.mask_bits(simd.equal(chunk, needle))
        if hits != 0 {
            for hits & 1 == 0 {
                hits = hits >> 1
                i += 1
            }
            return i
        }
        i += 32
    }
    for i < data.len {
        if data[i] == value { return i }
        i += 1
    }
    return data.len
}
