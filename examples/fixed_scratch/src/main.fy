use std.scratch as scratch

export update(data: edit []u8, size: usize) -> usize {
    assert(scratch.reset(data))
    bytes := scratch.reserve(data, size, 16)
    assert(bytes.len == size)
    assert(unsafe { ptr_to_addr(bytes as *u8) } % 16 == 0)
    bytes[0] = 37
    bytes[size - 1] = 5
    return (bytes[0] as usize) + (bytes[size - 1] as usize)
}

export early(data: edit []u8) {
    assert(scratch.reset(data))
    page := scratch.reserve(data, 16, 64)
    assert(page.len == 16)
    assert(unsafe { ptr_to_addr(page as *u8) } % 64 == 0)
    marker := scratch.reserve(data, 1, 1)
    assert(marker.len == 1)
    marker[0] = 77
    cursor := scratch.used(data)
    assert(scratch.reserve(data, data.len, 8).len == 0)
    assert(scratch.used(data) == cursor)
    assert(data[cursor - 1] == 77)
}

main() -> i32 {
    var storage: [128]u8 = [0 repeat 128]
    early(edit storage[1..127])
    var total: usize = 0
    for i in 0..100000 {
        total += update(edit storage[1..127], 2 + i % 32)
    }
    assert(total == 4200000)
    assert(storage[0] == 0 && storage[127] == 0)
    return 0
}
