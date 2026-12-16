@link_name("malloc")
@ffi_unchecked
extern C reserve_raw(size: usize) -> *void

@link_name("free")
@ffi_unchecked
extern C release_raw(p: *void)

export resource Matcher {
    data: *void
    length: usize
    matched: usize
    folding: bool
    drop {
        unsafe { release_raw(self.data) }
    }
}

fold(c: u8, enabled: bool) -> u8 {
    if enabled && c >= 65 && c <= 90 { return c + 32 }
    return c
}

/// One allocation holds the failure table and a private needle copy.
export compile(needle: view []u8, ignore_ascii_case: bool) -> result[Matcher, u32] {
    n := needle.len
    if n == 0 || n > 2049638230412172401 { return .err(1) }
    p := unsafe { reserve_raw(n * 9) }
    if p == null { return .err(2) }
    unsafe {
        table := ptr_cast@[usize](p)
        data := ptr_cast@[u8](p)
        base := n * 8
        table[0] = 0
        data[base] = fold(needle[0], ignore_ascii_case)
        var i: usize = 1
        var j: usize = 0
        for i < n {
            c := fold(needle[i], ignore_ascii_case)
            data[base + i] = c
            for j > 0 && c != data[base + j] { j = table[j - 1] }
            if c == data[base + j] { j += 1 }
            table[i] = j
            i += 1
        }
    }
    return .ok(Matcher { data: p, length: n, matched: 0, folding: ignore_ascii_case })
}

export reset(m: edit Matcher) { m.matched = 0 }

/// Count overlapping matches ending in this chunk.
export feed(m: edit Matcher, chunk: view []u8) -> usize {
    var total: usize = 0
    var j: usize = m.matched
    n := m.length
    base := n * 8
    unsafe {
        table := ptr_cast@[usize](m.data)
        data := ptr_cast@[u8](m.data)
        var i: usize = 0
        for i < chunk.len {
            c := fold(chunk[i], m.folding)
            for j > 0 && c != data[base + j] { j = table[j - 1] }
            if c == data[base + j] { j += 1 }
            if j == n {
                total += 1
                j = table[j - 1]
            }
            i += 1
        }
    }
    m.matched = j
    return total
}
