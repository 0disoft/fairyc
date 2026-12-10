module std::bytes;

/// Owns a contiguous byte allocation and releases it automatically at scope exit.
pub resource Buffer {
    ptr mut void data;
    usize capacity;
    usize alignment;
    usize length;

    cleanup {
        let u32 dropped = unsafe {
            buffer_drop_raw(ref mut this as ptr mut void)
        };
    }
}

/// Reports the stable allocation status returned by the target runtime.
pub struct BufferError {
    u32 status;
}

@link_name("fy_std_buffer_initialize_v0")
unsafe extern C fn u32 buffer_initialize_raw(usize capacity, ptr mut void output) ;

@link_name("fy_std_buffer_reserve_v0")
unsafe extern C fn u32 buffer_reserve_raw(ptr mut void buffer, usize minimum_capacity) ;

@link_name("fy_std_buffer_append_v0")
unsafe extern C fn u32 buffer_append_raw(ptr mut void buffer, ptr u8 source, usize count) ;

@link_name("fy_std_buffer_resize_zeroed_v0")
unsafe extern C fn u32 buffer_resize_zeroed_raw(ptr mut void buffer, usize new_length) ;

@link_name("fy_std_buffer_truncate_v0")
unsafe extern C fn u32 buffer_truncate_raw(ptr mut void buffer, usize new_length) ;

@link_name("fy_std_buffer_clear_v0")
unsafe extern C fn u32 buffer_clear_raw(ptr mut void buffer) ;

@link_name("fy_std_buffer_drop_v0")
unsafe extern C fn u32 buffer_drop_raw(ptr mut void buffer) ;

fn Buffer empty_buffer() {
    return Buffer {
        .data = null,
        .capacity = 0,
        .alignment = 0,
        .length = 0,
    };
}

fn BufferError buffer_error(u32 status) {
    return BufferError { .status = status };
}

fn i32 discard_buffer(Buffer value) {
    return 0;
}

fn u8 signed_decimal_digit(i64 value) {
    return if (value == -9 || value == 9) {
        57
    } else if (value == -8 || value == 8) {
        56
    } else if (value == -7 || value == 7) {
        55
    } else if (value == -6 || value == 6) {
        54
    } else if (value == -5 || value == 5) {
        53
    } else if (value == -4 || value == 4) {
        52
    } else if (value == -3 || value == 3) {
        51
    } else if (value == -2 || value == 2) {
        50
    } else if (value == -1 || value == 1) {
        49
    } else {
        48
    };
}

/// Creates an empty buffer without allocating.
pub fn Buffer empty() {
    return empty_buffer();
}

/// Creates an empty buffer with at least the requested capacity.
pub fn Result<Buffer, BufferError> with_capacity(usize capacity) {
    var Buffer output = empty_buffer();
    let u32 status = unsafe {
        buffer_initialize_raw(capacity, ref mut output as ptr mut void)
    };
    return if (status == 0) {
        .ok(output)
    } else {
        let i32 discarded = discard_buffer(output);
        .err(buffer_error(status))
    };
}

/// Copies the exact bytes in source into a newly owned buffer.
pub fn Result<Buffer, BufferError> copy(ref u8[] source) {
    var Buffer output = empty_buffer();
    let u32 initialized = unsafe {
        buffer_initialize_raw(source.len, ref mut output as ptr mut void)
    };
    return if (initialized != 0) {
        let i32 discarded = discard_buffer(output);
        .err(buffer_error(initialized))
    } else {
        let u32 appended = unsafe {
            buffer_append_raw(ref mut output as ptr mut void, source as ptr u8, source.len)
        };
        if (appended == 0) {
            .ok(output)
        } else {
            let i32 discarded = discard_buffer(output);
            .err(buffer_error(appended))
        }
    };
}

/// Returns the initialized byte count.
pub fn usize len(ref Buffer buffer) {
    return buffer.length;
}

/// Returns the allocation capacity in bytes.
pub fn usize capacity(ref Buffer buffer) {
    return buffer.capacity;
}

/// Reports whether the initialized byte count is zero.
pub fn bool is_empty(ref Buffer buffer) {
    return buffer.length == 0;
}

/// Compares exact logical bytes without allocation or text interpretation; not constant-time.
pub fn bool equal(ref u8[] left, ref u8[] right) {
    if (left.len != right.len) {
        return false;
    }
    var usize at = 0;
    while (at < left.len) {
        if (left[at] != right[at]) {
            return false;
        }
        at += 1;
    }
    return true;
}

/// Orders unsigned logical bytes lexicographically, returning exactly -1, 0 or 1; not constant-time.
pub fn i32 compare(ref u8[] left, ref u8[] right) {
    var usize at = 0;
    while (at < left.len && at < right.len) {
        if (left[at] < right[at]) {
            return -1;
        }
        if (left[at] > right[at]) {
            return 1;
        }
        at += 1;
    }
    if (left.len < right.len) {
        return -1;
    }
    if (left.len > right.len) {
        return 1;
    }
    return 0;
}

/// Reports the first failed precondition, including the byte offset of an invalid digit.
pub enum HexDecodeError {
    OddLength;
    OutputTooSmall;
    InvalidDigit { usize offset; };
}

fn u8 lower_hex_digit(u8 byte) {
    if (byte >= 48 && byte <= 57) { return byte - 48; }
    if (byte >= 97 && byte <= 102) { return byte - 97 + 10; }
    return 16;
}

fn usize first_invalid_lower_hex_digit(ref u8[] source) {
    var usize at = 0;
    while (at < source.len) {
        if (lower_hex_digit(source[at]) == 16) { return at; }
        at += 1;
    }
    return source.len;
}

fn void write_valid_lower_hex(ref u8[] source, ref mut u8[] output) {
    let usize count = source.len / 2;
    var usize written = 0;
    while (written < count) {
        let usize pair = written * 2;
        output[written] = lower_hex_digit(source[pair]) * 16 + lower_hex_digit(source[pair + 1]);
        written += 1;
    }
}

/// Decodes ASCII [0-9a-f] pairs into output and returns the number of bytes written.
/// Checks length, capacity, then digits in order. Errors leave all of output unchanged.
/// InvalidDigit offsets start at zero. Successful calls preserve the unused output suffix.
pub fn Result<usize, HexDecodeError> decode_lower_hex(ref u8[] source, ref mut u8[] output) {
    if (source.len % 2 != 0) { return .err(.OddLength); }
    let usize count = source.len / 2;
    if (count > output.len) { return .err(.OutputTooSmall); }
    let usize invalid = first_invalid_lower_hex_digit(source);
    if (invalid != source.len) { return .err(.InvalidDigit { .offset = invalid }); }
    write_valid_lower_hex(source, output);
    return .ok(count);
}

/// Reports the first failed precondition or the stable Buffer allocation status.
pub enum HexAppendError {
    OddLength;
    LimitExceeded;
    InvalidDigit { usize offset; };
    Allocation { u32 status; };
}

/// Appends decoded ASCII [0-9a-f] pairs and returns the number of bytes appended.
/// The limit includes the existing initialized prefix. Every error preserves the Buffer.
pub fn Result<usize, HexAppendError> append_lower_hex(
    ref mut Buffer buffer, ref u8[] source, usize maximum_length
) {
    if (source.len % 2 != 0) { return .err(.OddLength); }
    let usize count = source.len / 2;
    let usize start = len(buffer);
    if (start > maximum_length || count > maximum_length - start) { return .err(.LimitExceeded); }
    let usize invalid = first_invalid_lower_hex_digit(source);
    if (invalid != source.len) { return .err(.InvalidDigit { .offset = invalid }); }
    if (count == 0) { return .ok(0); }
    let usize end = start + count;
    switch (resize_zeroed(buffer, end)) {
        case .ok(_): {}
        case .err(error): { return .err(.Allocation { .status = error_status(error) }); }
    };
    let ref mut u8[] output = view_mut(buffer);
    write_valid_lower_hex(source, output[start..end]);
    return .ok(count);
}

/// Borrows the initialized prefix for read-only access.
pub fn ref u8[] view(ref Buffer buffer) {
    return unsafe {
        byte_slice::from_raw_parts(buffer, buffer.data, buffer.length)
    };
}

/// Borrows the initialized prefix for exclusive mutation without changing its length.
pub fn ref mut u8[] view_mut(ref mut Buffer buffer) {
    return unsafe {
        byte_slice::from_raw_parts_mut(buffer, buffer.data, buffer.length)
    };
}

/// Ensures capacity is at least minimum_capacity and returns the resulting capacity.
pub fn Result<usize, BufferError> reserve(ref mut Buffer buffer, usize minimum_capacity) {
    let u32 status = unsafe {
        buffer_reserve_raw(buffer as ptr mut void, minimum_capacity)
    };
    return if (status == 0) {
        .ok(buffer.capacity)
    } else {
        .err(buffer_error(status))
    };
}

/// Appends source exactly and returns the new initialized byte count.
pub fn Result<usize, BufferError> append(ref mut Buffer buffer, ref u8[] source) {
    let u32 status = unsafe {
        buffer_append_raw(buffer as ptr mut void, source as ptr u8, source.len)
    };
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    };
}

/// Appends one byte and returns the new initialized byte count.
pub fn Result<usize, BufferError> append_byte(ref mut Buffer buffer, u8 value) {
    let u32 status = unsafe {
        buffer_append_raw(buffer as ptr mut void, ref value as ptr u8, 1)
    };
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    };
}

/// Appends canonical locale-independent decimal ASCII for value.
pub fn Result<usize, BufferError> append_i32(ref mut Buffer buffer, i32 value) {
    var u8[11] digits = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0];
    var usize position = 11;
    var i32 remaining = value;
    while (remaining <= -10 || remaining >= 10) {
        position -= 1;
        digits[position] = signed_decimal_digit((remaining % 10) as i64);
        remaining /= 10;
    }
    position -= 1;
    digits[position] = signed_decimal_digit(remaining as i64);
    if (value < 0) {
        position -= 1;
        digits[position] = 45;
    }
    let ref u8[] encoded = ref digits;
    return append(buffer, encoded[position..]);
}

/// Appends canonical locale-independent decimal ASCII for value.
pub fn Result<usize, BufferError> append_i64(ref mut Buffer buffer, i64 value) {
    var u8[20] digits = [
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
    ];
    var usize position = 20;
    var i64 remaining = value;
    while (remaining <= -10 || remaining >= 10) {
        position -= 1;
        digits[position] = signed_decimal_digit(remaining % 10);
        remaining /= 10;
    }
    position -= 1;
    digits[position] = signed_decimal_digit(remaining);
    if (value < 0) {
        position -= 1;
        digits[position] = 45;
    }
    let ref u8[] encoded = ref digits;
    return append(buffer, encoded[position..]);
}

/// Appends canonical locale-independent decimal ASCII for value.
pub fn Result<usize, BufferError> append_u32(ref mut Buffer buffer, u32 value) {
    var u8[10] digits = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0];
    let ref u8[] alphabet = b"0123456789";
    var usize position = 10;
    var u32 remaining = value;
    while (remaining >= 10) {
        position -= 1;
        digits[position] = alphabet[(remaining % 10) as usize];
        remaining /= 10;
    }
    position -= 1;
    digits[position] = alphabet[remaining as usize];
    let ref u8[] encoded = ref digits;
    return append(buffer, encoded[position..]);
}

/// Appends canonical locale-independent decimal ASCII for value.
pub fn Result<usize, BufferError> append_usize(ref mut Buffer buffer, usize value) {
    var u8[20] digits = [
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
    ];
    let ref u8[] alphabet = b"0123456789";
    var usize position = 20;
    var usize remaining = value;
    while (remaining >= 10) {
        position -= 1;
        digits[position] = alphabet[remaining % 10];
        remaining /= 10;
    }
    position -= 1;
    digits[position] = alphabet[remaining];
    let ref u8[] encoded = ref digits;
    return append(buffer, encoded[position..]);
}

/// Appends exactly ASCII true or false for value.
pub fn Result<usize, BufferError> append_bool(ref mut Buffer buffer, bool value) {
    return if (value) {
        append(buffer, b"true")
    } else {
        append(buffer, b"false")
    };
}

/// Changes the initialized byte count, zero-filling every newly exposed byte.
pub fn Result<usize, BufferError> resize_zeroed(ref mut Buffer buffer, usize new_length) {
    let u32 status = unsafe {
        buffer_resize_zeroed_raw(buffer as ptr mut void, new_length)
    };
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    };
}

/// Shrinks the initialized prefix and returns the new byte count.
pub fn Result<usize, BufferError> truncate(ref mut Buffer buffer, usize new_length) {
    let u32 status = unsafe {
        buffer_truncate_raw(buffer as ptr mut void, new_length)
    };
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    };
}

/// Sets the initialized byte count to zero while retaining the allocation.
pub fn Result<usize, BufferError> clear(ref mut Buffer buffer) {
    let u32 status = unsafe {
        buffer_clear_raw(buffer as ptr mut void)
    };
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    };
}

/// Returns the stable allocation status code carried by error.
pub fn u32 error_status(BufferError error) {
    return error.status;
}
