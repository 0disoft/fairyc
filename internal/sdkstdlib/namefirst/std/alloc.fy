/// Owns bulk-allocation storage used only through lexical Region capabilities.
export resource Arena {
    head: *void
    generation: usize
    active_region: u8

    drop {
        dropped: u32 = unsafe {
            arena_drop_raw(edit self as *void)
        }
    }
}

/// Reports the stable allocation status returned by the target runtime.
export struct AllocError {
    status: u32
}

@link_name("fy_std_arena_initialize_v0")
@ffi_unchecked
extern C arena_initialize_raw(output: *void) -> u32

@link_name("fy_std_arena_drop_v0")
@ffi_unchecked
extern C arena_drop_raw(arena: *void) -> u32

empty_arena() -> Arena {
    return Arena {
        head: null,
        generation: 0,
        active_region: 0,
    }
}

alloc_error(status: u32) -> AllocError {
    return AllocError { status: status }
}

discard_arena(value: Arena) -> i32 {
    return 0
}

/// Creates an empty Arena backed by the target SystemHeap implementation.
export create() -> result[Arena, AllocError] {
    var output: Arena = empty_arena()
    status: u32 = unsafe {
        arena_initialize_raw(edit output as *void)
    }
    return if (status == 0) {
        .ok(move output)
    } else {
        discarded: i32 = discard_arena(move output)
        .err(alloc_error(status))
    }
}

/// Returns the stable allocation status code carried by error.
export error_status(error: AllocError) -> u32 {
    return error.status
}
