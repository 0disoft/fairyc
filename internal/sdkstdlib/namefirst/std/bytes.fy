use std.num as num

/// Owns a contiguous byte allocation and releases it automatically at scope exit.
export resource Buffer {
    data: *void
    capacity: usize
    alignment: usize
    length: usize

    drop {
        dropped: u32 = unsafe {
            buffer_drop_raw(edit self as *void)
        }
    }
}

/// Reports the stable allocation status returned by the target runtime.
export struct BufferError {
    status: u32
}

@link_name("fy_std_buffer_initialize_v0")
@ffi_unchecked
extern C buffer_initialize_raw(capacity: usize, output: *void) -> u32

@link_name("fy_std_buffer_reserve_v0")
@ffi_unchecked
extern C buffer_reserve_raw(buffer: *void, minimum_capacity: usize) -> u32

@link_name("fy_std_buffer_append_v0")
@ffi_unchecked
extern C buffer_append_raw(buffer: *void, source: *const u8, count: usize) -> u32

@link_name("fy_std_buffer_resize_zeroed_v0")
@ffi_unchecked
extern C buffer_resize_zeroed_raw(buffer: *void, new_length: usize) -> u32

@link_name("fy_std_buffer_truncate_v0")
@ffi_unchecked
extern C buffer_truncate_raw(buffer: *void, new_length: usize) -> u32

@link_name("fy_std_buffer_clear_v0")
@ffi_unchecked
extern C buffer_clear_raw(buffer: *void) -> u32

@link_name("fy_std_buffer_drop_v0")
@ffi_unchecked
extern C buffer_drop_raw(buffer: *void) -> u32

empty_buffer() -> Buffer {
    return Buffer {
        data: null,
        capacity: 0,
        alignment: 0,
        length: 0,
    }
}

buffer_error(status: u32) -> BufferError {
    return BufferError { status: status }
}

discard_buffer(value: Buffer) -> i32 {
    return 0
}

/// Creates an empty buffer without allocating.
export empty() -> Buffer {
    return empty_buffer()
}

/// Creates an empty buffer with at least the requested capacity.
export with_capacity(capacity: usize) -> result[Buffer, BufferError] {
    var output: Buffer = empty_buffer()
    status: u32 = unsafe {
        buffer_initialize_raw(capacity, edit output as *void)
    }
    return if (status == 0) {
        .ok(move output)
    } else {
        discarded: i32 = discard_buffer(move output)
        .err(buffer_error(status))
    }
}

/// Copies the exact bytes in source into a newly owned buffer.
export copy(source: view []u8) -> result[Buffer, BufferError] {
    var output: Buffer = empty_buffer()
    initialized: u32 = unsafe {
        buffer_initialize_raw(source.len, edit output as *void)
    }
    return if (initialized != 0) {
        discarded: i32 = discard_buffer(move output)
        .err(buffer_error(initialized))
    } else {
        appended: u32 = unsafe {
            buffer_append_raw(edit output as *void, source as *const u8, source.len)
        }
        if (appended == 0) {
            .ok(move output)
        } else {
            discarded: i32 = discard_buffer(move output)
            .err(buffer_error(appended))
        }
    }
}

/// Returns the initialized byte count.
export len(buffer: view Buffer) -> usize {
    return buffer.length
}

/// Returns the allocation capacity in bytes.
export capacity(buffer: view Buffer) -> usize {
    return buffer.capacity
}

/// Reports whether the initialized byte count is zero.
export is_empty(buffer: view Buffer) -> bool {
    return buffer.length == 0
}

/// Compares exact logical bytes without allocation or text interpretation; not constant-time.
export equal(left: view []u8, right: view []u8) -> bool {
    if (left.len != right.len) {
        return false
    }
    var at: usize = 0
    for (at < left.len) {
        if (left[at] != right[at]) {
            return false
        }
        at += 1
    }
    return true
}

/// Orders unsigned logical bytes lexicographically, returning exactly -1, 0 or 1; not constant-time.
export compare(left: view []u8, right: view []u8) -> i32 {
    var at: usize = 0
    for (at < left.len && at < right.len) {
        if (left[at] < right[at]) {
            return -1
        }
        if (left[at] > right[at]) {
            return 1
        }
        at += 1
    }
    if (left.len < right.len) {
        return -1
    }
    if (left.len > right.len) {
        return 1
    }
    return 0
}

/// Reports the first failed precondition, including the byte offset of an invalid digit.
export enum HexDecodeError {
    OddLength
    OutputTooSmall
    InvalidDigit { offset: usize }
}

lower_hex_digit(byte: u8) -> u8 {
    if (byte >= 48 && byte <= 57) { return byte - 48 }
    if (byte >= 97 && byte <= 102) { return byte - 97 + 10 }
    return 16
}

first_invalid_lower_hex_digit(source: view []u8) -> usize {
    var at: usize = 0
    for (at < source.len) {
        if (lower_hex_digit(source[at]) == 16) { return at }
        at += 1
    }
    return source.len
}

write_valid_lower_hex(source: view []u8, output: edit []u8) {
    count: usize = source.len / 2
    var written: usize = 0
    for (written < count) {
        pair: usize = written * 2
        output[written] = lower_hex_digit(source[pair]) * 16 + lower_hex_digit(source[pair + 1])
        written += 1
    }
}

/// Decodes ASCII [0-9a-f] pairs into output and returns the number of bytes written.
/// Checks length, capacity, then digits in order. Errors leave all of output unchanged.
/// InvalidDigit offsets start at zero. Successful calls preserve the unused output suffix.
export decode_lower_hex(source: view []u8, output: edit []u8) -> result[usize, HexDecodeError] {
    if (source.len % 2 != 0) { return .err(.OddLength) }
    count: usize = source.len / 2
    if (count > output.len) { return .err(.OutputTooSmall) }
    invalid: usize = first_invalid_lower_hex_digit(source)
    if (invalid != source.len) { return .err(.InvalidDigit { offset: invalid }) }
    write_valid_lower_hex(source, output)
    return .ok(count)
}

/// Reports the first failed precondition or the stable Buffer allocation status.
export enum HexAppendError {
    OddLength
    LimitExceeded
    InvalidDigit { offset: usize }
    Allocation { status: u32 }
}

/// Appends decoded ASCII [0-9a-f] pairs and returns the number of bytes appended.
/// The limit includes the existing initialized prefix. Every error preserves the Buffer.
export append_lower_hex(buffer: edit Buffer, source: view []u8, maximum_length: usize) -> result[usize, HexAppendError] {
    if (source.len % 2 != 0) { return .err(.OddLength) }
    count: usize = source.len / 2
    start: usize = len(buffer)
    if (start > maximum_length || count > maximum_length - start) { return .err(.LimitExceeded) }
    invalid: usize = first_invalid_lower_hex_digit(source)
    if (invalid != source.len) { return .err(.InvalidDigit { offset: invalid }) }
    if (count == 0) { return .ok(0) }
    end: usize = start + count
    switch (resize_zeroed(buffer, end)) {
        case .ok(_): {}
        case .err(error): { return .err(.Allocation { status: error_status(error) }) }
    }
    output: edit []u8 = view_mut(buffer)
    write_valid_lower_hex(source, output[start..end])
    return .ok(count)
}

/// Borrows the initialized prefix for read-only access.
@returns_borrow(buffer)
export view(buffer: view Buffer) -> view []u8 {
    return unsafe {
        byte_slice.from_raw_parts(buffer, buffer.data, buffer.length)
    }
}

/// Borrows the initialized prefix for exclusive mutation without changing its length.
@returns_borrow(buffer)
export view_mut(buffer: edit Buffer) -> edit []u8 {
    return unsafe {
        byte_slice.from_raw_parts_mut(buffer, buffer.data, buffer.length)
    }
}

/// Ensures capacity is at least minimum_capacity and returns the resulting capacity.
export reserve(buffer: edit Buffer, minimum_capacity: usize) -> result[usize, BufferError] {
    status: u32 = unsafe {
        buffer_reserve_raw(buffer as *void, minimum_capacity)
    }
    return if (status == 0) {
        .ok(buffer.capacity)
    } else {
        .err(buffer_error(status))
    }
}

/// Appends source exactly and returns the new initialized byte count.
export append(buffer: edit Buffer, source: view []u8) -> result[usize, BufferError] {
    status: u32 = unsafe {
        buffer_append_raw(buffer as *void, source as *const u8, source.len)
    }
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    }
}

/// Appends one byte and returns the new initialized byte count.
export append_byte(buffer: edit Buffer, value: u8) -> result[usize, BufferError] {
    status: u32 = unsafe {
        buffer_append_raw(buffer as *void, view value as *const u8, 1)
    }
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    }
}

/// Appends canonical locale-independent decimal ASCII for value.
export append_i32(buffer: edit Buffer, value: i32) -> result[usize, BufferError] {
    return append_i64(buffer, value as i64)
}

/// Appends canonical locale-independent decimal ASCII for value.
export append_i64(buffer: edit Buffer, value: i64) -> result[usize, BufferError] {
    var digits: [20]u8 = [0 repeat 20]
    count: usize = switch (num.format_i64_decimal(value, edit digits)) {
        case .ok(written): { written }
        case .err(_): {
            assert(false)
            0
        }
    }
    encoded: view []u8 = view digits
    return append(buffer, encoded[..count])
}

/// Appends canonical locale-independent decimal ASCII for value.
export append_u32(buffer: edit Buffer, value: u32) -> result[usize, BufferError] {
    return append_usize(buffer, value as usize)
}

/// Appends canonical locale-independent decimal ASCII for value.
export append_usize(buffer: edit Buffer, value: usize) -> result[usize, BufferError] {
    var digits: [20]u8 = [
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
    ]
    alphabet: view []u8 = b"0123456789"
    var position: usize = 20
    var remaining: usize = value
    for (remaining >= 10) {
        position -= 1
        digits[position] = alphabet[remaining % 10]
        remaining /= 10
    }
    position -= 1
    digits[position] = alphabet[remaining]
    encoded: view []u8 = view digits
    return append(buffer, encoded[position..])
}

/// Appends exactly ASCII true or false for value.
export append_bool(buffer: edit Buffer, value: bool) -> result[usize, BufferError] {
    return if (value) {
        append(buffer, b"true")
    } else {
        append(buffer, b"false")
    }
}

/// Changes the initialized byte count, zero-filling every newly exposed byte.
export resize_zeroed(buffer: edit Buffer, new_length: usize) -> result[usize, BufferError] {
    status: u32 = unsafe {
        buffer_resize_zeroed_raw(buffer as *void, new_length)
    }
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    }
}

/// Shrinks the initialized prefix and returns the new byte count.
export truncate(buffer: edit Buffer, new_length: usize) -> result[usize, BufferError] {
    status: u32 = unsafe {
        buffer_truncate_raw(buffer as *void, new_length)
    }
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    }
}

/// Sets the initialized byte count to zero while retaining the allocation.
export clear(buffer: edit Buffer) -> result[usize, BufferError] {
    status: u32 = unsafe {
        buffer_clear_raw(buffer as *void)
    }
    return if (status == 0) {
        .ok(buffer.length)
    } else {
        .err(buffer_error(status))
    }
}

/// Returns the stable allocation status code carried by error.
export error_status(error: BufferError) -> u32 {
    return error.status
}
