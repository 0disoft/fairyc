@link_name("aligned_alloc")
@ffi_unchecked
extern C allocate_raw(alignment: usize, size: usize) -> *void

@link_name("free")
@ffi_unchecked
extern C free_raw(p: *void)

export resource Aligned {
    address: *void
    size: usize
    drop {
        unsafe { free_raw(self.address) }
    }
}

/// Returns error 1 for invalid size/alignment and 2 on allocation failure.
export aligned(size: usize, alignment: usize) -> result[Aligned, u32] {
    if size == 0 || (alignment != 16 && alignment != 32 && alignment != 64) {
        return .err(1)
    }
    if size > 18446744073709551615 - (alignment - 1) { return .err(1) }
    rounded := (size + (alignment - 1)) / alignment * alignment
    p := unsafe { allocate_raw(alignment, rounded) }
    if p == null { return .err(2) }
    unsafe { mem.zero(ptr_cast@[u8](p), size) }
    return .ok(Aligned { address: p, size: size })
}

export len(a: view Aligned) -> usize { return a.size }

export read(a: view Aligned, i: usize) -> u8 {
    assert(i < a.size)
    unsafe {
        p := ptr_cast@[u8](a.address)
        return p[i]
    }
}

export write(a: edit Aligned, i: usize, value: u8) {
    assert(i < a.size)
    unsafe {
        p := ptr_cast@[u8](a.address)
        p[i] = value
    }
}

@returns_borrow(a)
export bytes(a: view Aligned) -> view []u8 {
    return unsafe { storage_borrow@[[]u8](a, a.address, a.size) }
}

@returns_borrow(a)
export bytes_mut(a: edit Aligned) -> edit []u8 {
    return unsafe { storage_borrow_mut@[[]u8](a, a.address, a.size) }
}

export resource Buffer {
    data: *void
    length: usize
    capacity: usize
    drop {
        unsafe { free_raw(self.data) }
    }
}

export buffer() -> result[Buffer, u32] {
    p := unsafe { allocate_raw(64, 64) }
    if p == null { return .err(2) }
    return .ok(Buffer { data: p, length: 0, capacity: 64 })
}

@returns_borrow(a)
export contents(a: view Buffer) -> view []u8 {
    return unsafe { storage_borrow@[[]u8](a, a.data, a.length) }
}

@returns_borrow(a)
export contents_mut(a: edit Buffer) -> edit []u8 {
    return unsafe { storage_borrow_mut@[[]u8](a, a.data, a.length) }
}

export reserve(a: edit Buffer, minimum: usize) -> result[usize, u32] {
    if minimum <= a.capacity { return .ok(a.capacity) }
    if minimum > 18446744073709551552 { return .err(1) }
    var n := (minimum + 63) / 64 * 64
    if a.capacity <= 9223372036854775744 && n < a.capacity * 2 {
        n = a.capacity * 2
    }
    p := unsafe { allocate_raw(64, n) }
    if p == null { return .err(2) }
    unsafe {
        mem.copy_raw(ptr_cast@[u8](p), ptr_cast@[u8](a.data), a.length)
        free_raw(a.data)
    }
    a.data = p
    a.capacity = n
    return .ok(n)
}

export resize(a: edit Buffer, size: usize) -> usize fails u32 {
    _: usize = try reserve(a, size)
    if size > a.length {
        unsafe { mem.zero(ptr_offset(ptr_cast@[u8](a.data), a.length), size - a.length) }
    }
    a.length = size
    return size
}

export clear(a: edit Buffer) { a.length = 0 }

export append(a: edit Buffer, value: u8) -> usize fails u32 {
    next := a.length + 1
    _: usize = try reserve(a, next)
    unsafe {
        p := ptr_cast@[u8](a.data)
        p[a.length] = value
    }
    a.length += 1
    return a.length
}

export copy(dst: edit []u8, src: view []u8) -> usize {
    return mem.copy(dst, src)
}

export fill(dst: edit []u8, value: u8) {
    mem.fill(dst, value)
}

export move_within(data: edit []u8, dst: usize, src: usize, size: usize) {
    assert(dst <= data.len && src <= data.len)
    assert(size <= data.len - dst && size <= data.len - src)
    if dst > src {
        var i := size
        for i > 0 {
            i -= 1
            data[dst + i] = data[src + i]
        }
    } else {
        for i in 0..size { data[dst + i] = data[src + i] }
    }
}
