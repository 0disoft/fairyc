read(input: view []u8, offset: usize) -> u64 {
    v := bytes.read_u64_be(input, offset) catch e { return 0 }
    return v
}

export value(offset: u32) -> u64 {
    return read(b"\x00\x80\xe1\xf2\xff\x00\x7f\xf8\x01\x10\x02\x23\x45\x67\x89", offset as usize)
}

reason(input: view []u8, offset: usize) -> u32 {
    v := bytes.read_u64_le(input, offset) catch e { return e }
    return 0
}

legacy(input: view []u8, offset: usize) -> usize {
    n := bytes.read_u32_be(input, offset) catch err { return err }
    return 0
}

export probe() -> i32 {
    for i in 0..8 {
        a := bytes.read_u16_le(b"\x80\x81\x82\x83\x84\x85\x86\x87\x88", i) catch e { return 1 }
        b := bytes.read_u16_be(b"\x80\x81\x82\x83\x84\x85\x86\x87\x88", i) catch e { return 2 }
        if (a as usize) != 0x8180 + i * 257 || (b as usize) != 0x8081 + i * 257 { return 3 }
        lo := bytes.read_u64_le(b"\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f", i) catch e { return 4 }
        hi := bytes.read_u64_be(b"\x0f\x0e\x0d\x0c\x0b\x0a\x09\x08\x07\x06\x05\x04\x03\x02\x01", 7 - i) catch e { return 5 }
        if lo != hi { return 6 }
        s16le := bytes.read_i16_le(b"\x80\x81\x82\x83\x84\x85\x86\x87\x88", i) catch e { return 27 }
        s16be := bytes.read_i16_be(b"\x88\x87\x86\x85\x84\x83\x82\x81\x80", 7 - i) catch e { return 28 }
        if s16le != s16be || s16le >= 0 { return 29 }
        s32le := bytes.read_i32_le(b"\x80\x81\x82\x83\x84\x85\x86\x87\x88\x89\x8a", i) catch e { return 30 }
        s32be := bytes.read_i32_be(b"\x8a\x89\x88\x87\x86\x85\x84\x83\x82\x81\x80", 7 - i) catch e { return 31 }
        if s32le != s32be || s32le >= 0 { return 32 }
        s64le := bytes.read_i64_le(b"\x80\x81\x82\x83\x84\x85\x86\x87\x88\x89\x8a\x8b\x8c\x8d\x8e", i) catch e { return 33 }
        s64be := bytes.read_i64_be(b"\x8e\x8d\x8c\x8b\x8a\x89\x88\x87\x86\x85\x84\x83\x82\x81\x80", 7 - i) catch e { return 34 }
        if s64le != s64be || s64le >= 0 { return 35 }
    }
    a := bytes.read_i16_be(b"\x80\x00", 0) catch e { return 7 }
    b := bytes.read_i16_le(b"\xff\xff", 0) catch e { return 8 }
    c := bytes.read_i32_le(b"\x00\x00\x00\x80", 0) catch e { return 9 }
    d := bytes.read_i32_be(b"\x7f\xff\xff\xff", 0) catch e { return 10 }
    e := bytes.read_i64_be(b"\x80\x00\x00\x00\x00\x00\x00\x00", 0) catch err { return 11 }
    f := bytes.read_i64_le(b"\xff\xff\xff\xff\xff\xff\xff\xff", 0) catch err { return 12 }
    if a != -32768 || b != -1 || c != -2147483648 || d != 2147483647 { return 13 }
    if e != -9223372036854775808 || f != -1 { return 14 }
    u := bytes.read_u64_le(b"\xff\xff\xff\xff\xff\xff\xff\xff", 0) catch err { return 15 }
    if u != 18446744073709551615 { return 16 }
    max: usize = ~0
    if reason(b"", 0) != 2 || reason(b"", 1) != 1 { return 17 }
    if reason(b"12345678", 0) != 0 || reason(b"12345678", 1) != 2 { return 18 }
    if reason(b"12345678", 8) != 2 || reason(b"12345678", 9) != 1 { return 19 }
    if reason(b"12345678", max) != 1 || reason(b"12345678", max - 1) != 1 { return 20 }
    if bytes.read_u16_be(b"1", 0).is_ok || bytes.read_i32_be(b"123", 0).is_ok { return 21 }
    if value(7) != 0xf801100223456789 { return 22 }
    if legacy(b"abc", max) != max || legacy(b"abc", 2) != 2 { return 23 }
    le32 := bytes.read_u32_le(b"\x01\x02\x03\x80", 0) catch err { return 24 }
    if le32 != 0x80030201 { return 25 }
    if bytes.read_i16_le(b"1", 0).is_ok || bytes.read_i64_le(b"1234567", 0).is_ok { return 26 }
    return 0
}

main() -> i32 { return probe() }
