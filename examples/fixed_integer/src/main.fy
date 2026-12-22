add_error(x: u64, y: u64) -> u32 {
    n := bits.u64_checked_add(x, y) catch err { return err }
    return 0
}

sub_error(x: u64, y: u64) -> u32 {
    n := bits.u64_checked_sub(x, y) catch err { return err }
    return 0
}

mul_error(x: u64, y: u64) -> u32 {
    n := bits.u64_checked_mul(x, y) catch err { return err }
    return 0
}

div_error(x: u64, y: u64) -> u32 {
    n := bits.u64_checked_div(x, y) catch err { return err }
    return 0
}

rem_error(x: u64, y: u64) -> u32 {
    n := bits.u64_checked_rem(x, y) catch err { return err }
    return 0
}

signed_div_error(x: i64, y: i64) -> u32 {
    n := bits.i64_checked_div(x, y) catch err { return err }
    return 0
}

signed_rem_error(x: i64, y: i64) -> u32 {
    n := bits.i64_checked_rem(x, y) catch err { return err }
    return 0
}

shift_error(x: u64, n: u32) -> u32 {
    y := bits.u64_checked_shl(x, n) catch err { return err }
    return 0
}

narrow_error(x: u64) -> u32 {
    y := bits.u64_checked_u32(x) catch err { return err }
    return 0
}

signed_error(x: u64) -> u32 {
    y := bits.u64_checked_i64(x) catch err { return err }
    return 0
}

export probe() -> i32 {
    max: u64 = 18446744073709551615
    high: u64 = 0x8000000000000000
    min: i64 = -9223372036854775808
    if bits.u64_cmp(max, 0xffffffffffffffff) != 0 { return 1 }
    if bits.u64_cmp(high, 9223372036854775807) != 1 { return 2 }
    if bits.u64_cmp(high, 9223372036854775809) != -1 { return 3 }
    if bits.u64_cmp(bits.u64_from_i64_bits(min), high) != 0 { return 4 }
    if bits.u64_to_i64_bits(max) != -1 { return 5 }
    odd := bits.u64_from_words(1, 0x200000)
    if bits.u64_cmp(odd, 9007199254740993) != 0 { return 6 }
    if bits.u64_low(odd) != 1 || bits.u64_high(odd) != 2097152 { return 7 }
    if bits.u64_cmp(bits.u64_not(0), max) != 0 { return 8 }
    if bits.u64_cmp(bits.u64_and(max, high), high) != 0 { return 9 }
    if bits.u64_cmp(bits.u64_or(high, 1), 9223372036854775809) != 0 { return 10 }
    if bits.u64_cmp(bits.u64_xor(high, max), 0x7fffffffffffffff) != 0 { return 11 }
    left := bits.u64_checked_shl(1, 63) catch err { return 12 }
    right := bits.u64_checked_shr(high, 63) catch err { return 13 }
    if bits.u64_cmp(left, high) != 0 || bits.u64_cmp(right, 1) != 0 { return 14 }
    if shift_error(1, 64) != 3 || bits.u64_checked_shr(max, 64).is_ok { return 15 }
    word := bits.u64_checked_u32(4294967295) catch err { return 16 }
    if word != 0xffffffff || narrow_error(4294967296) != 1 { return 17 }
    signed := bits.u64_checked_i64(0x7fffffffffffffff) catch err { return 18 }
    if signed != 9223372036854775807 || signed_error(high) != 1 { return 19 }
    sum := bits.u64_checked_add(9223372036854775807, high) catch err { return 20 }
    diff := bits.u64_checked_sub(sum, high) catch err { return 21 }
    product := bits.u64_checked_mul(4294967295, 4294967297) catch err { return 22 }
    if bits.u64_cmp(sum, max) != 0 || bits.u64_cmp(product, max) != 0 { return 23 }
    if bits.u64_cmp(diff, 9223372036854775807) != 0 { return 24 }
    if add_error(max, 1) != 1 || sub_error(0, 1) != 1 || mul_error(high, 2) != 1 { return 25 }
    if bits.u64_cmp(bits.u64_wrapping_add(max, 1), 0) != 0 { return 26 }
    if bits.u64_cmp(bits.u64_wrapping_sub(0, 1), max) != 0 { return 27 }
    if bits.u64_cmp(bits.u64_wrapping_mul(high, 2), 0) != 0 { return 28 }
    if bits.u64_cmp(bits.u64_saturating_add(max, 1), max) != 0 { return 29 }
    if bits.u64_cmp(bits.u64_saturating_sub(0, 1), 0) != 0 { return 30 }
    if bits.u64_cmp(bits.u64_saturating_mul(high, 2), max) != 0 { return 31 }
    q := bits.u64_checked_div(max, 3) catch err { return 32 }
    r := bits.u64_checked_rem(max, high) catch err { return 33 }
    if bits.u64_cmp(q, 0x5555555555555555) != 0 || bits.u64_cmp(r, diff) != 0 { return 34 }
    if div_error(1, 0) != 2 || rem_error(1, 0) != 2 { return 35 }
    if signed_div_error(min, -1) != 1 || signed_rem_error(min, -1) != 1 { return 36 }
    if signed_div_error(min, 0) != 2 || signed_rem_error(min, 0) != 2 { return 37 }
    quotient := bits.i64_checked_div(-7, 3) catch err { return 38 }
    remainder := bits.i64_checked_rem(-7, 3) catch err { return 39 }
    if quotient != -2 || remainder != -1 { return 40 }
    if bits.u64_checked_div(1, 0).is_ok || bits.u64_checked_rem(1, 0).is_ok { return 41 }
    if bits.i64_checked_div(-9223372036854775808, -1).is_ok { return 42 }
    if bits.i64_checked_rem(-9223372036854775808, -1).is_ok { return 43 }
    if bits.u64_cmp(bits.u64_saturating_mul(max, 0), 0) != 0 { return 44 }
    if bits.u64_cmp(bits.u64_wrapping_add(high, high), 0) != 0 { return 45 }
    return 0
}

main() -> i32 {
    return probe()
}

export calculate(op: u32, x: u64, y: u64) -> u64 {
    if op == 0 { return bits.u64_wrapping_add(x, y) }
    if op == 1 { return bits.u64_wrapping_sub(x, y) }
    if op == 2 { return bits.u64_wrapping_mul(x, y) }
    if op == 3 {
        q := bits.u64_checked_div(x, y) catch err { return 0 }
        return q
    }
    r := bits.u64_checked_rem(x, y) catch err { return 0 }
    return r
}

export status(op: u32, x: u64, y: u64) -> u32 {
    if op == 0 { return add_error(x, y) }
    if op == 1 { return sub_error(x, y) }
    if op == 2 { return mul_error(x, y) }
    if op == 3 { return div_error(x, y) }
    return rem_error(x, y)
}
