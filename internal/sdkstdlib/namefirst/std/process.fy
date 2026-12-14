@repr(C)
struct raw_process_args_result {
    status: u32
    needed: usize
}

/// Reports the raw failure status and the exact UTF-8 byte length required for success.
export struct ProcessArgError {
    status: u32
    needed: usize
}

@link_name("fy_std_process_arg_count_v0")
extern C process_arg_count_raw() -> usize

@link_name("fy_std_process_arg_v0")
@ffi_unchecked
extern C process_arg_raw(index: usize, data: *u8, capacity: usize) -> raw_process_args_result

checked_arg_result(status: u32, needed: usize) -> result[usize, ProcessArgError] {
    return if (status == 0) {
        .ok(needed)
    } else {
        .err(ProcessArgError {
            status: status,
            needed: needed,
        })
    }
}

/// Returns the number of process arguments, including the executable name at index 0.
export arg_count() -> usize {
    return unsafe {
        process_arg_count_raw()
    }
}

/// Copies the UTF-8 bytes of one process argument into buffer and returns their exact length.
/// Status 1 is index out of range, status 2 is invalid or unavailable Unicode argv, and
/// status 3 is buffer too small with `needed` carrying the full UTF-8 byte length.
export arg(index: usize, buffer: edit []u8) -> result[usize, ProcessArgError] {
    result: raw_process_args_result = unsafe {
        process_arg_raw(index, buffer as *u8, buffer.len)
    }
    return checked_arg_result(result.status, result.needed)
}
