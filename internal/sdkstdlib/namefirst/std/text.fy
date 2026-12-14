use std.bytes as bytes

@repr(C)
struct raw_text_view {
    data: *const u8
    length: usize
}

@repr(C)
struct raw_text_result {
    status: u32
    allocation_status: u32
}

/// Reports the stable text and allocation statuses returned by the target runtime.
export struct TextError {
    status: u32
    allocation_status: u32
}

/// Locates the first invalid or incomplete UTF-8 sequence in the supplied view.
export struct UTF8Error {
    valid_prefix_len: usize
    truncated: bool
}

/// Owns valid UTF-8 bytes and releases them automatically at scope exit.
export resource String {
    data: *void
    capacity: usize
    alignment: usize
    length: usize

    drop {
        dropped: raw_text_result = unsafe {
            string_drop_storage_raw(edit self as *void)
        }
    }
}

/// Owns bytes terminated by one NUL byte with no interior NUL.
export resource CString {
    data: *void
    capacity: usize
    alignment: usize
    storage_length: usize

    drop {
        dropped: raw_text_result = unsafe {
            cstring_drop_storage_raw(edit self as *void)
        }
    }
}

@link_name("fy_std_string_copy_storage_v0")
@ffi_unchecked
extern C string_copy_storage_raw(input: *const raw_text_view, output: *void) -> raw_text_result

@link_name("fy_std_text_utf8_valid_v0")
@ffi_unchecked
extern C utf8_valid_raw(data: *const u8, length: usize) -> u32

@link_name("fy_std_text_scan_utf8_v0")
@ffi_unchecked
extern C scan_utf8_raw(data: *const u8, length: usize, valid_prefix_len: *usize) -> u32

@link_name("fy_std_string_append_storage_v0")
@ffi_unchecked
extern C string_append_storage_raw(value: *void, suffix: *const raw_text_view) -> raw_text_result

@link_name("fy_std_string_drop_storage_v0")
@ffi_unchecked
extern C string_drop_storage_raw(value: *void) -> raw_text_result

@link_name("fy_std_string_from_buffer_storage_v0")
@ffi_unchecked
extern C string_from_buffer_storage_raw(input: *void, output: *void) -> raw_text_result

@link_name("fy_std_string_into_buffer_storage_v0")
@ffi_unchecked
extern C string_into_buffer_storage_raw(input: *void, output: *void) -> raw_text_result

@link_name("fy_std_cstring_from_text_storage_v0")
@ffi_unchecked
extern C cstring_from_text_storage_raw(input: *const raw_text_view, output: *void) -> raw_text_result

@link_name("fy_std_cstring_drop_storage_v0")
@ffi_unchecked
extern C cstring_drop_storage_raw(value: *void) -> raw_text_result

raw_view(value: view str) -> raw_text_view {
    return raw_text_view {
        data: unsafe { value as *const u8 },
        length: value.len,
    }
}

text_error(result: raw_text_result) -> TextError {
    return TextError {
        status: result.status,
        allocation_status: result.allocation_status,
    }
}

invalid_utf8_error() -> TextError {
    return TextError {
        status: 2,
        allocation_status: 0,
    }
}

empty_string() -> String {
    return String {
        data: null,
        capacity: 0,
        alignment: 0,
        length: 0,
    }
}

empty_cstring() -> CString {
    return CString {
        data: null,
        capacity: 0,
        alignment: 0,
        storage_length: 0,
    }
}

discard_string(value: String) -> i32 {
    return 0
}

discard_cstring(value: CString) -> i32 {
    return 0
}

discard_bytes_buffer(value: bytes.Buffer) -> i32 {
    return 0
}

/// Validates bytes as UTF-8 and returns an allocation-free view with the source borrow origin.
@returns_borrow(value)
export validate_utf8(value: view []u8) -> result[view str, TextError] {
    valid: u32 = unsafe {
        utf8_valid_raw(value as *const u8, value.len)
    }
    return if (valid == 1) {
        .ok(unsafe {
            str.from_raw_parts(value, value as *const u8, value.len)
        })
    } else {
        .err(invalid_utf8_error())
}
}

/// Validates bytes in one pass and returns a borrowed view without allocation.
/// On failure, the prefix length is measured in bytes from the start of this view.
/// The truncated flag means the final sequence could be completed by more bytes.
@returns_borrow(value)
export validate_utf8_detailed(value: view []u8) -> result[view str, UTF8Error] {
    var valid_prefix_len: usize = 0
    status: u32 = unsafe {
        scan_utf8_raw(value as *const u8, value.len, edit valid_prefix_len as *usize)
    }
    return if (status == 0) {
        .ok(unsafe {
            str.from_raw_parts(value, value as *const u8, value.len)
        })
    } else {
        .err(UTF8Error {
            valid_prefix_len: valid_prefix_len,
            truncated: status == 5,
        })
    }
}

/// Borrows valid UTF-8 text as the same immutable bytes without allocation or copying.
@returns_borrow(value)
export as_bytes(value: view str) -> view []u8 {
    return unsafe {
        byte_slice.from_raw_parts(value, value as *const u8, value.len)
    }
}

/// Copies valid UTF-8 text into a newly owned String.
export copy(value: view str) -> result[String, TextError] {
    var output: String = empty_string()
    input: raw_text_view = raw_view(value)
    result: raw_text_result = unsafe {
        string_copy_storage_raw(view input as *const raw_text_view, edit output as *void)
    }
    return if (result.status == 0) {
        .ok(move output)
    } else {
        discarded: i32 = discard_string(move output)
        .err(text_error(result))
    }
}

/// Converts an owned Buffer into a String without copying when its bytes are valid UTF-8.
/// Invalid UTF-8 returns the original Buffer unchanged with its storage intact.
export from_buffer(value: bytes.Buffer) -> result[String, bytes.Buffer] {
    var owned: bytes.Buffer = move value
    var output: String = empty_string()
    result: raw_text_result = unsafe {
        string_from_buffer_storage_raw(edit owned as *void, edit output as *void)
    }
    return if (result.status == 0) {
        discarded: i32 = discard_bytes_buffer(move owned)
        .ok(move output)
    } else {
        discarded: i32 = discard_string(move output)
        .err(move owned)
    }
}

/// Converts an owned String into a mutable Buffer in constant time without allocating or copying.
export into_buffer(value: String) -> bytes.Buffer {
    var owned: String = move value
    var output: bytes.Buffer = bytes.empty()
    transferred: raw_text_result = unsafe {
        string_into_buffer_storage_raw(edit owned as *void, edit output as *void)
    }
    discarded: i32 = discard_string(move owned)
    return move output
}

/// Appends valid UTF-8 text and returns the new byte length.
export append(value: edit String, suffix: view str) -> result[usize, TextError] {
    input: raw_text_view = raw_view(suffix)
    result: raw_text_result = unsafe {
        string_append_storage_raw(value as *void, view input as *const raw_text_view)
    }
    return if (result.status == 0) {
        .ok(value.length)
    } else {
        .err(text_error(result))
    }
}

/// Returns the UTF-8 byte length.
export string_len(value: view String) -> usize {
    return value.length
}

/// Reports whether the String contains no bytes.
export string_is_empty(value: view String) -> bool {
    return value.length == 0
}

/// Borrows the owned UTF-8 bytes as immutable text.
@returns_borrow(value)
export string_as_str(value: view String) -> view str {
    return unsafe {
        str.from_raw_parts(value, value.data, value.length)
    }
}

/// Copies text into a newly owned NUL-terminated CString.
export cstring_from_text(value: view str) -> result[CString, TextError] {
    var output: CString = empty_cstring()
    input: raw_text_view = raw_view(value)
    result: raw_text_result = unsafe {
        cstring_from_text_storage_raw(view input as *const raw_text_view, edit output as *void)
    }
    return if (result.status == 0) {
        .ok(move output)
    } else {
        discarded: i32 = discard_cstring(move output)
        .err(text_error(result))
    }
}

/// Returns the byte length excluding the terminating NUL.
export cstring_len(value: view CString) -> usize {
    return value.storage_length - 1
}

/// Reports whether the CString contains only its terminating NUL.
export cstring_is_empty(value: view CString) -> bool {
    return value.storage_length == 1
}

/// Borrows the owned NUL-terminated bytes as an immutable CStr.
@returns_borrow(value)
export cstring_as_cstr(value: view CString) -> view CStr {
    return unsafe {
        CStr.from_raw_parts(value, value.data, value.storage_length)
    }
}

/// Returns the stable text status code carried by error.
export error_status(error: TextError) -> u32 {
    return error.status
}

/// Returns the stable allocation status code carried by error.
export error_allocation_status(error: TextError) -> u32 {
    return error.allocation_status
}
