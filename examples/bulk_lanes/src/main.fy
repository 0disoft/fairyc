// The engine dispatches only complete 16-byte blocks on AMD64.
biased(x: vec[16, u8], i: usize) -> usize {
    a := simd.extract(x, i) as usize
    b := simd.extract(x, i + 1) as usize
    c := simd.extract(x, i + 2) as usize
    d := simd.extract(x, i + 3) as usize
    return a + b * 256 + c * 65536 + (d ^ 128) * 16777216
}

export lane(data: view []u8, mode: usize, field: usize, key: u8) -> usize {
    if data.len != 16 { return 0 }
    x := simd.read_u8x16(data, 0)
    if mode == 0 {
        return simd.dot_u8(x, simd.splat_u8x16(1)) as usize
    }
    if mode == 3 || mode == 7 {
        hits := simd.mask_bits(simd.equal(x, simd.splat_u8x16(key)))
        if mode == 7 { return bits.count_ones(hits) }
        return hits
    }
    if mode == 9 && field <= 4 {
        return biased(x, field) + biased(x, field + 8)
    }
    var step: usize = 4
    if mode == 5 { step = 2 }
    if (mode != 5 && mode != 6) || field >= step - 1 { return 0 }
    var total: usize = 0
    var i: usize = field
    for i < 16 {
        total += (simd.extract(x, i) as usize) + (simd.extract(x, i + 1) as usize) * 65536
        i += step
    }
    return total
}

export first(data: view []u8, key: u8) -> usize {
    var i: usize = 0
    for data.len - i >= 16 {
        hits := lane(data[i..i+16], 3, 0, key)
        if hits != 0 { return i + bits.trailing_zeros(hits) }
        i += 16
    }
    for i < data.len {
        if data[i] == key { return i }
        i += 1
    }
    return data.len
}

// Independent scalar oracle for the six candidate modes.
scalar(data: view []u8, mode: usize, field: usize, key: u8) -> usize {
    if data.len != 16 { return 0 }
    var total: usize = 0
    for i in 0..16 {
        v := data[i] as usize
        if mode == 0 { total += v }
        if mode == 3 && data[i] == key { total |= 1 << i }
        if mode == 7 && data[i] == key { total += 1 }
        if mode == 5 || mode == 6 {
            var step: usize = 4
            if mode == 5 { step = 2 }
            if i % step == field { total += v }
            if i % step == field + 1 { total += v * 65536 }
        }
        if mode == 9 && i % 8 == field {
            raw := bytes.read_u32_le(data, i) catch err { return 0 }
            total += (raw as usize) ^ 2147483648
        }
    }
    return total
}

main() -> i32 {
    data := b"0123456789abcdef!"
    if first(data, 33) != 16 || first(data, 102) != 15 || first(data, 0) != 17 { return 1 }
    if lane(data[0..16], 0, 0, 0) != 1122 { return 2 }
    block := data[0..16]
    for mode in 0..10 {
        if mode == 0 || mode == 3 || mode == 5 || mode == 6 || mode == 7 || mode == 9 {
            if scalar(block, mode, 0, 48) != lane(block, mode, 0, 48) { return 3 }
        }
    }
    return 0
}
