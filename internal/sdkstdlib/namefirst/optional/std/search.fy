/// First matching byte or the slice length. Padding never counts as input.
export find(data: view []u8, value: u8) -> usize {
    return find_impl(data, value)
}

@cpu(auto)
find_impl(data: view []u8, value: u8) -> usize {
    needle: vec[32, u8] = simd.splat(value)
    var i: usize = 0
    for data.len - i >= 128 {
        window := data[i..data.len]
        if window.len >= 128 {
            x := simd.equal(simd.read_u8x32(window, 0), needle)
            y := simd.equal(simd.read_u8x32(window, 32), needle)
            z := simd.equal(simd.read_u8x32(window, 64), needle)
            w := simd.equal(simd.read_u8x32(window, 96), needle)
            if simd.mask_bits(simd.or(simd.or(x, y), simd.or(z, w))) != 0 { break }
            i += 128
        } else { break }
    }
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

@layout(C)
struct Split {
    left: usize
    period: usize
}

// Maximal suffix in either lexical order, using a one-based sentinel.
suffix(x: view []u8, reverse: bool) -> Split {
    var left: usize = 0
    var j: usize = 0
    var k: usize = 1
    var p: usize = 1
    for k < x.len - j {
        a := x[left + (k - 1)]
        b := x[j + k]
        if a == b {
            if k == p {
                j += p
                k = 1
            } else { k += 1 }
        } else {
            if (a > b) != reverse {
                j += k
                k = 1
                p = j - left + 1
            } else {
                j += 1
                left = j
                k = 1
                p = 1
            }
        }
    }
    return Split { left: left, period: p }
}

// Two-way matching uses constant scratch space even for periodic needles.
two_way(data: view []u8, x: view []u8) -> usize {
    a := suffix(x, false)
    b := suffix(x, true)
    split := if a.left > b.left { a } else { b }
    left := split.left
    var period: usize = split.period
    var keep: usize = 0
    var prefix: usize = 0
    for prefix < left && x[prefix] == x[prefix + period] { prefix += 1 }
    if prefix == left {
        keep = x.len - period
    } else {
        period = left
        if x.len - left >= left { period = x.len - left + 1 }
    }
    var pos: usize = 0
    var saved: usize = 0
    for pos <= data.len - x.len {
        var i: usize = left
        if saved > i { i = saved }
        for i < x.len && x[i] == data[pos + i] { i += 1 }
        if i < x.len {
            pos += i - left + 1
            saved = 0
        } else {
            i = left
            for i > saved && x[i - 1] == data[pos + (i - 1)] { i -= 1 }
            if i <= saved { return pos }
            pos += period
            saved = keep
        }
    }
    return data.len
}

/// Return data.len on a miss, including partial matches at the end.
export pattern(data: view []u8, needle: view []u8) -> usize {
    if needle.len == 0 { return 0 }
    if needle.len > data.len { return data.len }
    if needle.len >= 8 { return two_way(data, needle) }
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
