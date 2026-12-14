/// Reports empty input, invalid ASCII decimal syntax, or an exceeded i64 bound.
export enum ParseI64Error {
    Empty
    InvalidDecimal
    OutOfRange
}

/// Parses all bytes as -?[0-9]+, returning the first syntax or range failure.
export parse_i64_decimal(raw: view []u8) -> result[i64, ParseI64Error] {
    if (raw.len == 0) { return .err(.Empty) }
    negative: bool = raw[0] == 45
    var at: usize = if (negative) { 1 } else { 0 }
    if (at == raw.len) { return .err(.InvalidDecimal) }
    limit: i64 = if (negative) { -9223372036854775808 } else { -9223372036854775807 }
    var value: i64 = 0
    for (at < raw.len) {
        byte: u8 = raw[at]
        if (byte < 48 || byte > 57) { return .err(.InvalidDecimal) }
        digit: i64 = (byte - 48) as i64
        // Preflight both arithmetic intermediates; never form positive MIN.
        if (value < limit / 10 || (value == limit / 10 && digit > -(limit % 10))) {
            return .err(.OutOfRange)
        }
        value = value * 10 - digit
        at += 1
    }
    return .ok(if (negative) { value } else { -value })
}

/// Reports the exact capacity needed to format the decimal value.
export enum FormatI64Error {
    BufferTooSmall { required: usize }
}

signed_decimal_digit(value: i64) -> u8 {
    return if (value == -9 || value == 9) { 57 }
    else if (value == -8 || value == 8) { 56 }
    else if (value == -7 || value == 7) { 55 }
    else if (value == -6 || value == 6) { 54 }
    else if (value == -5 || value == 5) { 53 }
    else if (value == -4 || value == 4) { 52 }
    else if (value == -3 || value == 3) { 51 }
    else if (value == -2 || value == 2) { 50 }
    else if (value == -1 || value == 1) { 49 }
    else { 48 }
}

/// Writes canonical decimal ASCII to the output prefix and returns the byte count.
/// Uses no heap, writes no terminator, and leaves bytes beyond the prefix unchanged.
/// On BufferTooSmall, leaves every output byte unchanged and returns the required count.
export format_i64_decimal(value: i64, output: edit []u8) -> result[usize, FormatI64Error] {
    var digits: [20]u8 = [0 repeat 20]
    var start: usize = 20
    var remaining: i64 = value
    // Keep the signed remainder so formatting never negates the i64 minimum.
    for (remaining <= -10 || remaining >= 10) {
        start -= 1
        digits[start] = signed_decimal_digit(remaining % 10)
        remaining /= 10
    }
    start -= 1
    digits[start] = signed_decimal_digit(remaining)
    if (value < 0) {
        start -= 1
        digits[start] = 45
    }

    required: usize = 20 - start
    if (output.len < required) { return .err(.BufferTooSmall { required: required }) }
    var at: usize = 0
    for (at < required) {
        output[at] = digits[start + at]
        at += 1
    }
    return .ok(required)
}

/// Reports a value that cannot be represented by the requested integer type.
export enum ConversionError {
    Negative
    OutOfRange
}

/// Returns the exact byte, Negative below zero, or OutOfRange above 255.
export u8_from_i64(value: i64) -> result[u8, ConversionError] {
    if (value < 0) { return .err(.Negative) }
    if (value > 255) { return .err(.OutOfRange) }
    var remaining: i64 = value
    var result: u8 = 0
    var power: u8 = 1
    for (remaining > 0) {
        if (remaining % 2 != 0) { result += power }
        remaining /= 2
        // The highest power is 128; never construct 256 in a u8.
        if (remaining > 0) { power *= 2 }
    }
    return .ok(result)
}

/// Returns the exact signed value, or OutOfRange above i64 maximum.
export i64_from_usize(value: usize) -> result[i64, ConversionError] {
    if (value > 9223372036854775807) {
        return .err(.OutOfRange)
    }
    var remaining: usize = value
    var result: i64 = 0
    var power: i64 = 1
    for (remaining > 0) {
        if (remaining % 2 != 0) {
            result += power
        }
        remaining /= 2
        // Avoid constructing the unrepresentable signed power 2^63.
        if (remaining > 0) {
            power *= 2
        }
    }
    return .ok(result)
}

/// Returns the exact unsigned value on x64, or Negative below zero.
export usize_from_i64(value: i64) -> result[usize, ConversionError] {
    if (value < 0) {
        return .err(.Negative)
    }
    var remaining: i64 = value
    var result: usize = 0
    var power: usize = 1
    for (remaining > 0) {
        if (remaining % 2 != 0) {
            result += power
        }
        remaining /= 2
        if (remaining > 0) {
            power *= 2
        }
    }
    return .ok(result)
}
