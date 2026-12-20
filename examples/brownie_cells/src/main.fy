extern C bc5_cell_low(value: i64) -> u32
extern C bc5_cell_high(value: i64) -> u32
extern C bc5_cell_from_words(low: u32, high: u32) -> i64
extern C bc5_add(a: i64, b: i64) -> i64

export echo(value: i64) -> i64 {
    return value
}

export low(value: i64) -> u32 {
    return unsafe { bc5_cell_low(value) }
}

export high(value: i64) -> u32 {
    return unsafe { bc5_cell_high(value) }
}

export join(low: u32, high: u32) -> i64 {
    return unsafe { bc5_cell_from_words(low, high) }
}

export add_bits(a: i64, b: i64) -> i64 {
    return unsafe { bc5_add(a, b) }
}
