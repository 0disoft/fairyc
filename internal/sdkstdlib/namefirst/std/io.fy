use std.num as num

@repr(C)
struct raw_console_write_result {
    status: u32
    written: usize
}

@repr(C)
struct raw_console_read_result {
    status: u32
    read: usize
}

/// Reports the raw failure status and the byte prefix completed before failure.
export struct ConsoleError {
    status: u32
    written: usize
}

/// Reports the raw failure status without treating an ordinary end-of-file as an error.
export struct ConsoleReadError {
    status: u32
    read: usize
}

@effects(console)
@link_name("fy_std_stdout_write_all_v0")
@ffi_unchecked
extern C stdout_write_all_raw(data: *const u8, length: usize) -> raw_console_write_result

@effects(console)
@link_name("fy_std_stdout_write_i32_v0")
extern C stdout_write_i32_raw(value: i32) -> raw_console_write_result

@effects(console)
@link_name("fy_std_stdout_write_u32_v0")
extern C stdout_write_u32_raw(value: u32) -> raw_console_write_result

@effects(console)
@link_name("fy_std_stdout_write_usize_v0")
extern C stdout_write_usize_raw(value: usize) -> raw_console_write_result

@effects(console)
@link_name("fy_std_stderr_write_all_v0")
@ffi_unchecked
extern C stderr_write_all_raw(data: *const u8, length: usize) -> raw_console_write_result

@effects(console)
@link_name("fy_std_stderr_write_i32_v0")
extern C stderr_write_i32_raw(value: i32) -> raw_console_write_result

@effects(console)
@link_name("fy_std_stderr_write_u32_v0")
extern C stderr_write_u32_raw(value: u32) -> raw_console_write_result

@effects(console)
@link_name("fy_std_stderr_write_usize_v0")
extern C stderr_write_usize_raw(value: usize) -> raw_console_write_result

@effects(console)
@link_name("fy_std_stdin_read_v0")
@ffi_unchecked
extern C stdin_read_raw(data: *u8, length: usize) -> raw_console_read_result

checked_write_result(status: u32, written: usize) -> result[usize, ConsoleError] {
    return if (status == 0) {
        .ok(written)
    } else {
        .err(ConsoleError {
            status: status,
            written: written,
        })
    }
}

checked_read_result(status: u32, read: usize) -> result[usize, ConsoleReadError] {
    return if (status == 0) {
        .ok(read)
    } else {
        .err(ConsoleReadError {
            status: status,
            read: read,
        })
    }
}

/// Writes the exact UTF-8 bytes in text to stdout without adding a newline.
@effects(console)
export write(text: view str) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stdout_write_all_raw(text as *const u8, text.len)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes the exact bytes in data to stdout without UTF-8 validation or a newline.
@effects(console)
export write_bytes(data: view []u8) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stdout_write_all_raw(data as *const u8, data.len)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes value as locale-independent decimal ASCII to stdout without adding a newline.
@effects(console)
export write_i32(value: i32) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stdout_write_i32_raw(value)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes value as locale-independent decimal ASCII without allocation or a newline.
@effects(console)
export write_i64(value: i64) -> result[usize, ConsoleError] {
    var digits: [20]u8 = [0 repeat 20]
    count: usize = switch (num.format_i64_decimal(value, edit digits)) {
        case .ok(written): { written }
        case .err(_): {
            assert(false)
            0
        }
    }
    encoded: view []u8 = view digits
    return write_bytes(encoded[..count])
}

/// Writes value as locale-independent decimal ASCII to stdout without adding a newline.
@effects(console)
export write_u32(value: u32) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stdout_write_u32_raw(value)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes value as locale-independent decimal ASCII to stdout without adding a newline.
@effects(console)
export write_usize(value: usize) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stdout_write_usize_raw(value)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes the exact ASCII text true or false to stdout without adding a newline.
@effects(console)
export write_bool(value: bool) -> result[usize, ConsoleError] {
    return if (value) {
        write("true")
    } else {
        write("false")
    }
}

/// Writes the exact UTF-8 bytes in text to stderr without adding a newline.
@effects(console)
export write_stderr(text: view str) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stderr_write_all_raw(text as *const u8, text.len)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes the exact bytes in data to stderr without UTF-8 validation or a newline.
@effects(console)
export write_stderr_bytes(data: view []u8) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stderr_write_all_raw(data as *const u8, data.len)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes value as locale-independent decimal ASCII to stderr without adding a newline.
@effects(console)
export write_stderr_i32(value: i32) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stderr_write_i32_raw(value)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes value as locale-independent decimal ASCII without allocation or a newline.
@effects(console)
export write_stderr_i64(value: i64) -> result[usize, ConsoleError] {
    var digits: [20]u8 = [0 repeat 20]
    count: usize = switch (num.format_i64_decimal(value, edit digits)) {
        case .ok(written): { written }
        case .err(_): {
            assert(false)
            0
        }
    }
    encoded: view []u8 = view digits
    return write_stderr_bytes(encoded[..count])
}

/// Writes value as locale-independent decimal ASCII to stderr without adding a newline.
@effects(console)
export write_stderr_u32(value: u32) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stderr_write_u32_raw(value)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes value as locale-independent decimal ASCII to stderr without adding a newline.
@effects(console)
export write_stderr_usize(value: usize) -> result[usize, ConsoleError] {
    result: raw_console_write_result = unsafe {
        stderr_write_usize_raw(value)
    }
    return checked_write_result(result.status, result.written)
}

/// Writes the exact ASCII text true or false to stderr without adding a newline.
@effects(console)
export write_stderr_bool(value: bool) -> result[usize, ConsoleError] {
    return if (value) {
        write_stderr("true")
    } else {
        write_stderr("false")
    }
}

/// Reads at most buffer.len exact bytes from stdin a successful zero count is end-of-file.
@effects(console)
export read_stdin(buffer: edit []u8) -> result[usize, ConsoleReadError] {
    result: raw_console_read_result = unsafe {
        stdin_read_raw(buffer as *u8, buffer.len)
    }
    return checked_read_result(result.status, result.read)
}
