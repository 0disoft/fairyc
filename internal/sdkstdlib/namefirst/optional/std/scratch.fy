/// Begin a new region. Only the cursor is overwritten.
export reset(data: edit []u8) -> bool {
    if data.len < size_of(usize) { return false }
    unsafe { mem.write_unaligned@[usize](data as *u8, size_of(usize)) }
    return true
}

/// First unused byte, including the header and alignment padding.
/// Zero denotes an invalid cursor or a buffer shorter than its header.
export used(data: view []u8) -> usize {
    if data.len < size_of(usize) { return 0 }
    n := unsafe { mem.read_unaligned@[usize](data as *const u8) }
    if n < size_of(usize) || n > data.len { return 0 }
    return n
}

/// Reserve nonempty bytes aligned at their actual address. Failure returns
/// an empty borrow without changing the cursor or any payload byte.
@returns_borrow(data)
export reserve(data: edit []u8, size: usize, alignment: usize) -> edit []u8 {
    if size == 0 || alignment == 0 || (alignment & (alignment - 1)) != 0 {
        return data[0..0]
    }
    cursor := used(data)
    if cursor == 0 { return data[0..0] }
    base := unsafe { ptr_to_addr(data as *u8) }
    remaining := data.len - cursor
    // Mask before adding. Even the largest power of two fits twice minus two.
    mask := alignment - 1
    offset := ((base & mask) + (cursor & mask)) & mask
    padding := (alignment - offset) & mask
    if padding > remaining || size > remaining - padding { return data[0..0] }
    start := cursor + padding
    end := start + size
    unsafe { mem.write_unaligned@[usize](data as *u8, end) }
    return data[start..end]
}
