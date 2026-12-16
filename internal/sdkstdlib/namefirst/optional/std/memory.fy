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
