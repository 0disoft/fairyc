/// First matching byte or the slice length. Padding never counts as input.
export find(data: view []u8, value: u8) -> usize {
    if data.len >= 8192 { return find_impl(data, value) }
    needle: vec[32, u8] = simd.splat(value)
    var i: usize = 0
    for data.len - i >= 32 {
        chunk := simd.read_u8x32(data, i)
        hits := simd.mask_bits(simd.equal(chunk, needle))
        if hits != 0 {
            return i + bits.trailing_zeros(hits)
        }
        i += 32
    }
    for i < data.len {
        if data[i] == value { return i }
        i += 1
    }
    return data.len
}

@cpu(auto)
find_impl(data: view []u8, value: u8) -> usize {
    needle: vec[32, u8] = simd.splat(value)
    var i: usize = 0
    for data.len - i >= 32 {
        chunk := simd.read_u8x32(data, i)
        hits := simd.mask_bits(simd.equal(chunk, needle))
        if hits != 0 {
            return i + bits.trailing_zeros(hits)
        }
        i += 32
    }
    for i < data.len {
        if data[i] == value { return i }
        i += 1
    }
    return data.len
}

/// Return data.len on a miss, including partial matches at the end.
export pattern(data: view []u8, needle: view []u8) -> usize {
    if needle.len == 0 { return 0 }
    if needle.len > data.len { return data.len }
    var i: usize = 0
    for i <= data.len - needle.len {
        offset := find(data[i..data.len], needle[0])
        i += offset
        if i > data.len - needle.len { return data.len }
        var j: usize = 1
        for j < needle.len && data[i + j] == needle[j] { j += 1 }
        if j == needle.len { return i }
        i += 1
    }
    return data.len
}

@cpu(auto)
count_impl(data: view []u8, value: u8) -> usize {
    needle: vec[32, u8] = simd.splat(value)
    var i: usize = 0
    var total: usize = 0
    for data.len - i >= 32 {
        hits := simd.mask_bits(simd.equal(simd.read_u8x32(data, i), needle))
        total += bits.count_ones(hits)
        i += 32
    }
    for i < data.len {
        if data[i] == value { total += 1 }
        i += 1
    }
    return total
}

export count(data: view []u8, value: u8) -> usize {
    return count_impl(data, value)
}

export either(data: view []u8, first: u8, second: u8) -> usize {
    a: vec[32, u8] = simd.splat(first)
    b: vec[32, u8] = simd.splat(second)
    var i: usize = 0
    for data.len - i >= 32 {
        v := simd.read_u8x32(data, i)
        if simd.mask_bits(simd.or(simd.equal(v, a), simd.equal(v, b))) != 0 { break }
        i += 32
    }
    for i < data.len {
        if data[i] == first || data[i] == second { return i }
        i += 1
    }
    return data.len
}
