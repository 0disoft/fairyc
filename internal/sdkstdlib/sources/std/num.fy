module std::num;

/// Reports empty input, invalid ASCII decimal syntax, or an exceeded i64 bound.
pub enum ParseI64Error {
    Empty;
    InvalidDecimal;
    OutOfRange;
}

/// Parses all bytes as -?[0-9]+, returning the first syntax or range failure.
pub fn Result<i64, ParseI64Error> parse_i64_decimal(ref u8[] raw) {
    if (raw.len == 0) { return .err(.Empty); }
    let bool negative = raw[0] == 45;
    var usize at = if (negative) { 1 } else { 0 };
    if (at == raw.len) { return .err(.InvalidDecimal); }
    let i64 limit = if (negative) { -9223372036854775808 } else { -9223372036854775807 };
    var i64 value = 0;
    while (at < raw.len) {
        let u8 byte = raw[at];
        if (byte < 48 || byte > 57) { return .err(.InvalidDecimal); }
        let i64 digit = (byte - 48) as i64;
        // Preflight both arithmetic intermediates; never form positive MIN.
        if (value < limit / 10 || (value == limit / 10 && digit > -(limit % 10))) {
            return .err(.OutOfRange);
        }
        value = value * 10 - digit;
        at += 1;
    }
    return .ok(if (negative) { value } else { -value });
}

/// Reports the exact capacity needed to format the decimal value.
pub enum FormatI64Error {
    BufferTooSmall { usize required; };
}

fn u8 signed_decimal_digit(i64 value) {
    return if (value == -9 || value == 9) { 57 }
    else if (value == -8 || value == 8) { 56 }
    else if (value == -7 || value == 7) { 55 }
    else if (value == -6 || value == 6) { 54 }
    else if (value == -5 || value == 5) { 53 }
    else if (value == -4 || value == 4) { 52 }
    else if (value == -3 || value == 3) { 51 }
    else if (value == -2 || value == 2) { 50 }
    else if (value == -1 || value == 1) { 49 }
    else { 48 };
}

/// Writes canonical decimal ASCII to the output prefix and returns the byte count.
/// Uses no heap, writes no terminator, and leaves bytes beyond the prefix unchanged.
/// On BufferTooSmall, leaves every output byte unchanged and returns the required count.
pub fn Result<usize, FormatI64Error> format_i64_decimal(i64 value, ref mut u8[] output) {
    var u8[20] digits = [0; 20];
    var usize start = 20;
    var i64 remaining = value;
    // Keep the signed remainder so formatting never negates the i64 minimum.
    while (remaining <= -10 || remaining >= 10) {
        start -= 1;
        digits[start] = signed_decimal_digit(remaining % 10);
        remaining /= 10;
    }
    start -= 1;
    digits[start] = signed_decimal_digit(remaining);
    if (value < 0) {
        start -= 1;
        digits[start] = 45;
    }

    let usize required = 20 - start;
    if (output.len < required) { return .err(.BufferTooSmall { .required = required }); }
    var usize at = 0;
    while (at < required) {
        output[at] = digits[start + at];
        at += 1;
    }
    return .ok(required);
}

/// Reports a value that cannot be represented by the requested integer type.
pub enum ConversionError {
    Negative;
    OutOfRange;
}

/// Returns the exact byte, Negative below zero, or OutOfRange above 255.
pub fn Result<u8, ConversionError> u8_from_i64(i64 value) {
    if (value < 0) { return .err(.Negative); }
    if (value > 255) { return .err(.OutOfRange); }
    var i64 remaining = value;
    var u8 result = 0;
    var u8 power = 1;
    while (remaining > 0) {
        if (remaining % 2 != 0) { result += power; }
        remaining /= 2;
        // The highest power is 128; never construct 256 in a u8.
        if (remaining > 0) { power *= 2; }
    }
    return .ok(result);
}

/// Returns the exact signed value, or OutOfRange above i64 maximum.
pub fn Result<i64, ConversionError> i64_from_usize(usize value) {
    if (value > 9223372036854775807) {
        return .err(.OutOfRange);
    }
    var usize remaining = value;
    var i64 result = 0;
    var i64 power = 1;
    while (remaining > 0) {
        if (remaining % 2 != 0) {
            result += power;
        }
        remaining /= 2;
        // Avoid constructing the unrepresentable signed power 2^63.
        if (remaining > 0) {
            power *= 2;
        }
    }
    return .ok(result);
}

/// Returns the exact unsigned value on x64, or Negative below zero.
pub fn Result<usize, ConversionError> usize_from_i64(i64 value) {
    if (value < 0) {
        return .err(.Negative);
    }
    var i64 remaining = value;
    var usize result = 0;
    var usize power = 1;
    while (remaining > 0) {
        if (remaining % 2 != 0) {
            result += power;
        }
        remaining /= 2;
        if (remaining > 0) {
            power *= 2;
        }
    }
    return .ok(result);
}
