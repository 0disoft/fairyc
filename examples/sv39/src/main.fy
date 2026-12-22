extern C board_probe(operation: usize) -> i32
extern C board_take(index: usize) -> usize
extern C board_return(token: usize) -> i32
extern C board_attach(token: usize, slot: usize, rights: usize) -> usize
extern C board_detach(mapping: usize) -> i32

resource Frame {
    token: usize
    drop { assert(unsafe { board_return(self.token) } == 0) }
}

resource Mapping {
    handle: usize
    drop { assert(unsafe { board_detach(self.handle) } == 0) }
}

@depends_on(owner)
bind(owner: view Frame, slot: usize, rights: usize) -> Mapping {
    h := unsafe { board_attach(owner.token, slot, rights) }
    assert(h != 0)
    return Mapping{handle: h}
}

@closes(mapping)
unmap(mapping: Mapping) {}
release(frame: Frame) {}

// The first lease is provisional until the second slot is available.
// On failure its drop runs before this function returns.
pair(first: view Frame, second: view Frame) -> bool {
    left := bind(first, 0, 3)
    h := unsafe { board_attach(second.token, 1, 1) }
    if h == 0 { return false }
    right := Mapping{handle: h}
    return true
}

main() -> i32 {
    old := unsafe { board_take(0) }
    assert(old != 0)
    a := Frame{token: old}
    b := Frame{token: unsafe { board_take(1) }}
    assert(b.token != 0)
    unsafe {
        assert(board_take(0) == 0)
        assert(board_attach(old, 0, 7) == 0)
        assert(board_attach(old, 0, 2) == 0)
        assert(board_attach(old, 2, 1) == 0)
        assert(board_probe(3) == 0)
    }
    occupied := bind(view b, 1, 1)
    assert(!pair(view a, view b))
    assert(unsafe { board_probe(4) } == 0)
    unmap(move occupied)
    assert(pair(view a, view b))
    rw := bind(view a, 0, 3)
    previous := rw.handle
    unsafe {
        assert(board_return(old) == -1)
        assert(board_probe(0) == 0)
        assert(board_probe(5) == 0)
    }
    unmap(move rw)
    assert(unsafe { board_probe(4) } == 0)
    ro := bind(view a, 0, 1)
    assert(unsafe { board_detach(previous) } == -1)
    assert(unsafe { board_probe(1) } == 0)
    unmap(move ro)
    rx := bind(view a, 0, 5)
    assert(unsafe { board_probe(2) } == 42)
    unmap(move rx)
    release(move a)
    assert(unsafe { board_return(old) } == -1)
    fresh := Frame{token: unsafe { board_take(0) }}
    assert(fresh.token != 0 && fresh.token != old)
    assert(unsafe { board_return(old) } == -1)
    clean := bind(view fresh, 0, 1)
    assert(unsafe { board_probe(6) } == 0)
    unmap(move clean)
    release(move fresh)
    release(move b)
    return 0
}
