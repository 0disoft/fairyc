use std.scratch as scratch

extern C board_hart() -> usize
extern C board_dtb() -> usize

export memory_probe(data: edit []u8) -> i32 {
    assert(scratch.reset(data))
    bytes := scratch.reserve(data, 32, 16)
    assert(bytes.len == 32)
    bytes[0] = 37
    bytes[31] = 5
    return (bytes[0] as i32) + (bytes[31] as i32)
}

main() -> i32 {
    hart := unsafe { board_hart() }
    dtb := unsafe { board_dtb() }
    assert(hart == 0)
    assert(dtb != 0)
    var storage: [128]u8 = [0 repeat 128]
    assert(storage[0] == 0 && storage[127] == 0)
    assert(memory_probe(edit storage[1..127]) == 42)
    return 0
}
