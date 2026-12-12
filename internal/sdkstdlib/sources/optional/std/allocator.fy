module std::allocator;

@link_name("fy_private_vector_allocator_new_v1")
@ffi_unchecked
unsafe extern C fn ptr mut void new_raw(u32 policy, usize size, usize count, ptr mut void hooks);
@link_name("fy_private_vector_allocator_drop_v1")
@ffi_unchecked
unsafe extern C fn u32 drop_raw(ptr mut void owner);
@link_name("fy_private_vector_allocator_reset_v1")
@ffi_unchecked
unsafe extern C fn u32 reset_raw(ptr mut void owner);
@link_name("fy_private_vector_allocator_resize_v1")
@ffi_unchecked
unsafe extern C fn u32 resize_raw(ptr mut void storage, usize new_size, u32 buffer);
@link_name("fy_private_vector_allocator_length_v1")
@ffi_unchecked
unsafe extern C fn u32 length_raw(ptr mut void storage, usize length);

fn void update(ptr mut void storage, usize length) {
    assert(unsafe { length_raw(storage, length) } == 0);
}

/// Owns a stable allocation context. Each child retains a dependency on this owner.
pub resource Allocator {
    ptr mut void handle;
    cleanup {
        let u32 status = unsafe { drop_raw(this.handle) };
        assert(status == 0);
    }
}

fn Result<Allocator, u32> make(u32 policy, usize size, usize count, ptr mut void hooks) {
    let handle = unsafe { new_raw(policy, size, count, hooks) };
    return if (handle == null) { .err(1) } else { .ok(Allocator { .handle = handle }) };
}

pub fn Result<Allocator, u32> system() { return make(0, 0, 0, null); }
pub fn Result<Allocator, u32> fixed_buffer(usize bytes) { return make(1, bytes, 1, null); }
pub fn Result<Allocator, u32> bump(usize bytes) { return make(2, bytes, 1, null); }
pub fn Result<Allocator, u32> fixed_pool(usize slot_bytes, usize slots) { return make(3, slot_bytes, slots, null); }

/// The caller guarantees the native callback and context remain valid until cleanup.
pub unsafe fn Result<Allocator, u32> custom(ptr mut void hooks) { return make(4, 0, 0, hooks); }

pub fn u32 reset(ref mut Allocator owner) {
    return unsafe { reset_raw(owner.handle) };
}

fn void release(ptr mut void storage) {
    assert(unsafe { resize_raw(storage, 0, 1) } == 0);
}

/// An initialized byte span, zeroed on creation and growth.
pub resource Buffer {
    ptr mut void owner;
    ptr mut void data;
    usize length;
    usize bytes;
    usize alignment;
    cleanup { unsafe { release(ref mut this as ptr mut void); }; }
}

fn void discard_buffer(Buffer value) {}

@depends_on(owner)
pub fn Result<Buffer, u32> create_in(ref Allocator owner, usize size) {
    var Buffer value = Buffer { .owner = owner.handle, .data = null, .length = 0, .bytes = 0, .alignment = 1 };
    let status = unsafe { resize_raw(ref mut value as ptr mut void, size, 1) };
    return if (status == 0) { .ok(value) } else { discard_buffer(value); .err(status) };
}

@returns_borrow(value)
pub fn ref u8[] view(ref Buffer value) {
    return unsafe { storage_borrow<u8[]>(value, value.data, value.length) };
}

@returns_borrow(value)
pub fn ref mut u8[] view_mut(ref mut Buffer value) {
    return unsafe { storage_borrow_mut<u8[]>(value, value.data, value.length) };
}

pub fn Result<usize, u32> resize(ref mut Buffer value, usize size) {
    let status = unsafe { resize_raw(value as ptr mut void, size, 1) };
    return if (status == 0) { .ok(size) } else { .err(status) };
}

pub resource Vec<T> {
    ptr mut void owner;
    ptr mut void data;
    usize length;
    usize bytes;
    usize alignment;
    cleanup {
        while (this.length > 0) {
            unsafe { update(ref mut this as ptr mut void, this.length - 1); };
            let T element = unsafe { storage_take<T>(storage_element_address<T>(this.data, this.length)) };
        }
        unsafe { release(ref mut this as ptr mut void); };
    }
}

@depends_on(owner)
pub fn Vec<T> empty_in<T>(ref Allocator owner) {
    return Vec<T> { .owner = owner.handle, .data = null, .length = 0, .bytes = 0, .alignment = unsafe { storage_alignment<T>() } };
}

pub fn usize len<T>(ref Vec<T> value) { return value.length; }

pub fn Result<usize, u32> reserve<T>(ref mut Vec<T> value, usize minimum) {
    let size = unsafe { storage_size<T>() };
    if (minimum <= value.bytes / size) { return .ok(value.bytes / size); }
    if (minimum > 18446744073709551615 / size) { return .err(2); }
    let bytes = minimum * size;
    let status = unsafe { resize_raw(value as ptr mut void, bytes, 0) };
    return if (status == 0) { .ok(minimum) } else { .err(status) };
}

pub fn usize capacity<T>(ref Vec<T> value) {
    return value.bytes / unsafe { storage_size<T>() };
}

fn bool ensure_slot<T>(ref mut Vec<T> value, usize next) {
    let current = value.bytes / unsafe { storage_size<T>() };
    if (next <= current) { return true; }
    if (current > 1 && current <= 9223372036854775807) {
        if (reserve<T>(value, current * 2).is_ok) { return true; }
    }
    return reserve<T>(value, next).is_ok;
}

pub fn Result<usize, T> push<T>(ref mut Vec<T> value, T element) {
    if (value.length == 18446744073709551615) { return .err(element); }
    let next = value.length + 1;
    return if (ensure_slot<T>(value, next)) {
        unsafe { storage_put<T>(storage_element_address<T>(value.data, value.length), element); };
        unsafe { update(value as ptr mut void, next); };
        .ok(value.length)
    } else { .err(element) };
}

@returns_borrow(value)
pub fn ref T at<T>(ref Vec<T> value, usize index) {
    assert(index < value.length);
    return unsafe { storage_borrow<T>(value, storage_element_address<T>(value.data, index)) };
}

pub fn Option<T> pop<T>(ref mut Vec<T> value) {
    return if (value.length == 0) { .none } else {
        unsafe { update(value as ptr mut void, value.length - 1); };
        .some(unsafe { storage_take<T>(storage_element_address<T>(value.data, value.length)) })
    };
}
