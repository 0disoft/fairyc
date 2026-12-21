extern C bc5_cell_low(value: i64) -> u32
extern C bc5_cell_high(value: i64) -> u32
extern C bc5_cell_from_words(low: u32, high: u32) -> i64
extern C bc5_bounded_word(value: usize) -> u32
extern C bc5_width() -> u32
extern C bc5_add(a: i64, b: i64) -> i64
extern C bc5_sub(a: i64, b: i64) -> i64
extern C bc5_mul(a: i64, b: i64) -> i64
extern C bc5_div(a: i64, b: i64) -> i64
extern C bc5_rem(a: i64, b: i64) -> i64
extern C bc5_extend(x: i64, width: u32, sign: u32) -> i64

export roundtrip(x: i64) -> i64 {
    low := unsafe { bc5_cell_low(x) }
    high := unsafe { bc5_cell_high(x) }
    return unsafe { bc5_cell_from_words(low, high) }
}
export word(x: u32) -> u32 { return unsafe { bc5_bounded_word(x as usize) } }
export width() -> u32 { return unsafe { bc5_width() } }
export add(a: i64, b: i64) -> i64 { return unsafe { bc5_add(a, b) } }
export sub(a: i64, b: i64) -> i64 { return unsafe { bc5_sub(a, b) } }
export mul(a: i64, b: i64) -> i64 { return unsafe { bc5_mul(a, b) } }
export div(a: i64, b: i64) -> i64 { return unsafe { bc5_div(a, b) } }
export rem(a: i64, b: i64) -> i64 { return unsafe { bc5_rem(a, b) } }
export extend(x: i64, bits: u32, sign: u32) -> i64 {
    return unsafe { bc5_extend(x, bits, sign) }
}
