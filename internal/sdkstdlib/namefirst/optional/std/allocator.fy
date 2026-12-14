@link_name("fy_private_vector_allocator_new_v1")
@ffi_unchecked
extern C new_raw(policy: u32, size: usize, count: usize, hooks: *void) -> *void
@link_name("fy_private_vector_allocator_drop_v1")
@ffi_unchecked
extern C drop_raw(owner: *void) -> u32
@link_name("fy_private_vector_allocator_reset_v1")
@ffi_unchecked
extern C reset_raw(owner: *void) -> u32
@link_name("fy_private_vector_allocator_resize_v1")
@ffi_unchecked
extern C resize_raw(storage: *void, new_size: usize, buffer: u32) -> u32
@link_name("fy_private_vector_allocator_length_v1")
@ffi_unchecked
extern C length_raw(storage: *void, length: usize) -> u32

update(storage: *void, length: usize) {
    assert(unsafe { length_raw(storage, length) } == 0)
}

/// Owns a stable allocation context. Each child retains a dependency on this owner.
export resource Allocator {
    handle: *void
    drop {
        status: u32 = unsafe { drop_raw(self.handle) }
        assert(status == 0)
    }
}

make(policy: u32, size: usize, count: usize, hooks: *void) -> result[Allocator, u32] {
    handle := unsafe { new_raw(policy, size, count, hooks) }
    return if (handle == null) { .err(1) } else { .ok(Allocator { handle: handle }) }
}

export system() -> result[Allocator, u32] { return make(0, 0, 0, null) }
export fixed_buffer(bytes: usize) -> result[Allocator, u32] { return make(1, bytes, 1, null) }
export bump(bytes: usize) -> result[Allocator, u32] { return make(2, bytes, 1, null) }
export fixed_pool(slot_bytes: usize, slots: usize) -> result[Allocator, u32] { return make(3, slot_bytes, slots, null) }

/// The caller guarantees the native callback and context remain valid until cleanup.
export unsafe custom(hooks: *void) -> result[Allocator, u32] { return make(4, 0, 0, hooks) }

export reset(owner: edit Allocator) -> u32 {
    return unsafe { reset_raw(owner.handle) }
}

release(storage: *void) {
    assert(unsafe { resize_raw(storage, 0, 1) } == 0)
}

/// An initialized byte span, zeroed on creation and growth.
export resource Buffer {
    owner: *void
    data: *void
    length: usize
    bytes: usize
    alignment: usize
    drop { unsafe { release(edit self as *void) } }
}

discard_buffer(value: Buffer) {}

@depends_on(owner)
export create_in(owner: view Allocator, size: usize) -> result[Buffer, u32] {
    var value: Buffer = Buffer { owner: owner.handle, data: null, length: 0, bytes: 0, alignment: 1 }
    status := unsafe { resize_raw(edit value as *void, size, 1) }
    return if (status == 0) { .ok(move value) } else {
        discard_buffer(move value)
        .err(status)
    }
}

@returns_borrow(value)
export view(value: view Buffer) -> view []u8 {
    return unsafe { storage_borrow@[[]u8](value, value.data, value.length) }
}

@returns_borrow(value)
export view_mut(value: edit Buffer) -> edit []u8 {
    return unsafe { storage_borrow_mut@[[]u8](value, value.data, value.length) }
}

export resize(value: edit Buffer, size: usize) -> result[usize, u32] {
    status := unsafe { resize_raw(value as *void, size, 1) }
    return if (status == 0) { .ok(size) } else { .err(status) }
}

export resource Vec[T] {
    owner: *void
    data: *void
    length: usize
    bytes: usize
    alignment: usize
    drop {
        for (self.length > 0) {
            unsafe { update(edit self as *void, self.length - 1) }
            element: T = unsafe { storage_take@[T](storage_element_address@[T](self.data, self.length)) }
        }
        unsafe { release(edit self as *void) }
    }
}

@depends_on(owner)
export empty_in[T](owner: view Allocator) -> Vec[T] {
    return Vec[T] { owner: owner.handle, data: null, length: 0, bytes: 0, alignment: unsafe { storage_alignment@[T]() } }
}

export len[T](value: view Vec[T]) -> usize { return value.length }

export reserve[T](value: edit Vec[T], minimum: usize) -> result[usize, u32] {
    size := unsafe { storage_size@[T]() }
    if (minimum <= value.bytes / size) { return .ok(value.bytes / size) }
    if (minimum > 18446744073709551615 / size) { return .err(2) }
    bytes := minimum * size
    status := unsafe { resize_raw(value as *void, bytes, 0) }
    return if (status == 0) { .ok(minimum) } else { .err(status) }
}

export capacity[T](value: view Vec[T]) -> usize {
    return value.bytes / unsafe { storage_size@[T]() }
}

ensure_slot[T](value: edit Vec[T], next: usize) -> bool {
    current := value.bytes / unsafe { storage_size@[T]() }
    if (next <= current) { return true }
    if (current > 1 && current <= 9223372036854775807) {
        if (reserve@[T](value, current * 2).is_ok) { return true }
    }
    return reserve@[T](value, next).is_ok
}

export push[T](value: edit Vec[T], element: T) -> result[usize, T] {
    if (value.length == 18446744073709551615) { return .err(move element) }
    next := value.length + 1
    return if (ensure_slot@[T](value, next)) {
        unsafe { storage_put@[T](storage_element_address@[T](value.data, value.length), move element) }
        unsafe { update(value as *void, next) }
        .ok(value.length)
    } else { .err(move element) }
}

@returns_borrow(value)
export at[T](value: view Vec[T], index: usize) -> view T {
    assert(index < value.length)
    return unsafe { storage_borrow@[T](value, storage_element_address@[T](value.data, index)) }
}

export pop[T](value: edit Vec[T]) -> option[T] {
    return if (value.length == 0) { .none } else {
        unsafe { update(value as *void, value.length - 1) }
        .some(unsafe { storage_take@[T](storage_element_address@[T](value.data, value.length)) })
    }
}
