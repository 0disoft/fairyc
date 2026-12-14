/// Owns a contiguous initialized prefix of moved elements.
export resource Vec[T] {
    data: *void
    bytes: usize
    alignment: usize
    length: usize
    element_size: usize
    element_alignment: usize

    drop {
        for (self.length > 0) {
            value: T = take_slot@[T](unsafe { pop_slot(edit self as *void, self.element_size) })
        }
        unsafe { release(edit self as *void) }
    }
}

@link_name("fy_private_vector_initialize_v0")
@ffi_unchecked
extern C initialize_raw(storage: *void, size: usize, alignment: usize) -> u32
@link_name("fy_private_vector_release_empty_v0")
@ffi_unchecked
extern C release_raw(storage: *void) -> u32
@link_name("fy_private_vector_reserve_v0")
@ffi_unchecked
extern C reserve_raw(storage: *void, capacity: usize) -> u32
@link_name("fy_private_vector_prepare_push_v0")
@ffi_unchecked
extern C prepare_raw(storage: *void, size: usize, output: *void) -> u32
@link_name("fy_private_vector_commit_push_v0")
@ffi_unchecked
extern C commit_raw(storage: *void, slot: *void, size: usize) -> u32
@link_name("fy_private_vector_pop_slot_v0")
@ffi_unchecked
extern C pop_slot_raw(storage: *void, size: usize) -> *void
// Keep raw checks shared instead of cloning them for every element type.
initialize(storage: *void, size: usize, alignment: usize) {
    assert(unsafe { initialize_raw(storage, size, alignment) } == 0)
}
commit(storage: *void, slot: *void, size: usize) {
    assert(unsafe { commit_raw(storage, slot, size) } == 0)
}
release(storage: *void) {
    assert(unsafe { release_raw(storage) } == 0)
}
nonnull(slot: *void) -> *void {
    assert(slot != null)
    return slot
}
pop_slot(storage: *void, size: usize) -> *void {
    return nonnull(unsafe { pop_slot_raw(storage, size) })
}
take_slot[T](slot: *void) -> T { return unsafe { storage_take@[T](slot) } }

/// Constructs an empty vector without allocating.
export empty[T]() -> Vec[T] {
    var value := Vec[T] { data: null, bytes: 0, alignment: 0, length: 0, element_size: 0, element_alignment: 0 }
    unsafe { initialize(edit value as *void, storage_size@[T](), storage_alignment@[T]()) }
    return move value
}

/// Returns the number of initialized elements.
export len[T](value: view Vec[T]) -> usize { return value.length }

/// Borrows the initialized byte prefix without copying or allocating.
/// The view and derived aliases keep the vector borrowed until their last use.
@returns_borrow(value)
export view_u8(value: view Vec[u8]) -> view []u8 {
    return unsafe { storage_borrow@[[]u8](value, value.data, value.length) }
}

/// Borrows the initialized byte prefix exclusively without copying or allocating.
/// Structural changes and other owner access wait until the last retained use.
@returns_borrow(value)
export view_mut_u8(value: edit Vec[u8]) -> edit []u8 {
    return unsafe { storage_borrow_mut@[[]u8](value, value.data, value.length) }
}

/// Borrows the initialized i64 prefix without copying or allocating.
/// Indices and slice bounds count elements. Mutation and move are forbidden
/// until the last use of this view or any derived subview.
@returns_borrow(value)
export view_i64(value: view Vec[i64]) -> view []i64 {
    return unsafe { storage_borrow@[[]i64](value, value.data, value.length) }
}

/// Borrows the initialized i64 prefix exclusively without allocating or copying.
/// Structural changes and other owner access wait until the last retained use.
@returns_borrow(value)
export view_mut_i64(value: edit Vec[i64]) -> edit []i64 {
    return unsafe { storage_borrow_mut@[[]i64](value, value.data, value.length) }
}

/// Borrows the initialized i32 prefix without copying or allocating.
/// Derived views keep the vector borrowed through their last use.
@returns_borrow(value)
export view_i32(value: view Vec[i32]) -> view []i32 {
    return unsafe { storage_borrow@[[]i32](value, value.data, value.length) }
}

/// Borrows the initialized i32 prefix exclusively; lengths count elements.
/// Structural changes and other owner access wait for the last retained use.
@returns_borrow(value)
export view_mut_i32(value: edit Vec[i32]) -> edit []i32 {
    return unsafe { storage_borrow_mut@[[]i32](value, value.data, value.length) }
}

/// Borrows the initialized u32 prefix without copying or allocating.
/// Derived views keep the vector borrowed through their last use.
@returns_borrow(value)
export view_u32(value: view Vec[u32]) -> view []u32 {
    return unsafe { storage_borrow@[[]u32](value, value.data, value.length) }
}

/// Borrows the initialized u32 prefix exclusively; lengths count elements.
/// Structural changes and other owner access wait for the last retained use.
@returns_borrow(value)
export view_mut_u32(value: edit Vec[u32]) -> edit []u32 {
    return unsafe { storage_borrow_mut@[[]u32](value, value.data, value.length) }
}

/// Borrows the initialized usize prefix without copying or allocating.
/// Derived views keep the vector borrowed through their last use.
@returns_borrow(value)
export view_usize(value: view Vec[usize]) -> view []usize {
    return unsafe { storage_borrow@[[]usize](value, value.data, value.length) }
}

/// Borrows the initialized usize prefix exclusively; lengths count elements.
/// Structural changes and other owner access wait for the last retained use.
@returns_borrow(value)
export view_mut_usize(value: edit Vec[usize]) -> edit []usize {
    return unsafe { storage_borrow_mut@[[]usize](value, value.data, value.length) }
}

/// Borrows the initialized prefix of an integer or scalar-field struct vector without copying.
/// The exact nominal type is preserved; structural mutation waits for last use.
@returns_borrow(value)
export view[T](value: view Vec[T]) -> view []T {
    return unsafe { storage_borrow@[[]T](value, value.data, value.length) }
}

/// Borrows the initialized prefix of an integer or plain struct vector exclusively.
/// Whole-element replacement is allowed; owner mutation waits for the last use.
@returns_borrow(value)
export view_mut[T](value: edit Vec[T]) -> edit []T {
    return unsafe { storage_borrow_mut@[[]T](value, value.data, value.length) }
}

/// Borrows an initialized element without moving it. An out-of-range index traps.
/// The vector cannot be mutated or moved while the returned reference is live.
@returns_borrow(value)
export at[T](value: view Vec[T], index: usize) -> view T {
    assert(index < value.length)
    return unsafe { storage_borrow@[T](value, nonnull(storage_element_address@[T](value.data, index))) }
}

/// Exclusively borrows an initialized element without moving it. An out-of-range index traps.
/// The vector cannot be borrowed again, mutated or moved while the reference is live.
@returns_borrow(value)
export at_mut[T](value: edit Vec[T], index: usize) -> edit T {
    assert(index < value.length)
    return unsafe { storage_borrow_mut@[T](value, nonnull(storage_element_address@[T](value.data, index))) }
}

/// Returns how many elements fit without growing the allocation.
export capacity[T](value: view Vec[T]) -> usize { return value.bytes / value.element_size }

/// Reports whether no elements are initialized.
export is_empty[T](value: view Vec[T]) -> bool { return value.length == 0 }

/// Grows capacity without consuming elements; an error leaves the vector unchanged.
export reserve[T](value: edit Vec[T], minimum_capacity: usize) -> result[usize, u32] {
    status := unsafe { reserve_raw(value as *void, minimum_capacity) }
    return if (status == 0) { .ok(value.bytes / value.element_size) } else { .err(status) }
}

/// Moves one element into the vector and returns the new length. On allocation
/// failure the original element is returned and the vector remains unchanged.
export push[T](value: edit Vec[T], element: T) -> result[usize, T] {
    var slot: *void = null
    status := unsafe { prepare_raw(value as *void, value.element_size, edit slot as *void) }
    return if (status == 0) {
        assert(slot != null)
        unsafe { storage_put@[T](slot, move element) }
        unsafe { commit(value as *void, slot, value.element_size) }
        .ok(value.length)
    } else { .err(move element) }
}

/// Moves one element into existing capacity and returns the new length.
/// A full vector is unchanged and the original element is returned.
export push_within_capacity[T](value: edit Vec[T], element: T) -> result[usize, T] {
    if (value.length == capacity@[T](value)) {
        return .err(move element)
    }
    return push@[T](value, move element)
}

/// Removes the last element and transfers ownership to the caller.
export pop[T](value: edit Vec[T]) -> option[T] {
    return if (value.length == 0) { .none } else {
        .some(take_slot@[T](unsafe { pop_slot(value as *void, value.element_size) }))
    }
}

/// Destroys the tail in reverse order and returns the number of removed elements.
/// Retains capacity. A length at or above the current length changes nothing.
export truncate[T](value: edit Vec[T], new_length: usize) -> usize {
    count := value.length
    for (value.length > new_length) {
        element: T = take_slot@[T](unsafe { pop_slot(value as *void, value.element_size) })
    }
    return count - value.length
}

/// Destroys all elements in reverse order while retaining capacity.
export clear[T](value: edit Vec[T]) -> usize {
    return truncate@[T](value, 0)
}
