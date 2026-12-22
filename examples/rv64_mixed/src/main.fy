extern C board_probe(operation: usize) -> i32
extern C board_take(index: usize) -> usize
extern C board_return(token: usize) -> i32
extern C board_attach(token: usize, slot: usize, rights: usize) -> usize
extern C board_detach(mapping: usize) -> i32
extern C board_map(address: usize, width: usize, rights: usize) -> usize
extern C board_read(handle: usize) -> i32
extern C board_write(handle: usize, value: i32) -> i32
extern C board_timer_wait() -> i32
extern C board_timer_stop() -> i32
extern C board_pop() -> i32
extern C board_dropped() -> i32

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

export timer_event(q: edit []usize, tick: usize) -> i32 {
    count := q[0]
    if count == 64 {
        q[1] = q[1] + 1
        return 0
    }
    slot := (q[2] + count) % 64
    at: usize = slot + 3
    q[at] = tick
    q[0] = count + 1
    return 0
}

send(status: usize, tx: usize, byte: i32) {
    unsafe {
        for {
            flags := board_read(status)
            assert(flags >= 0)
            if (flags / 32) % 2 == 1 { break }
        }
        assert(board_write(tx, byte) == 0)
    }
}

number(status: usize, tx: usize, value: i32) {
    var divisor: i32 = 100000
    for divisor > 0 {
        send(status, tx, 48 + (value / divisor) % 10)
        divisor = divisor / 10
    }
}

main() -> i32 {
    first := unsafe { board_take(0) }
    other := unsafe { board_take(1) }
    assert(first != 0 && other != 0)
    a := Frame{token: first}
    b := Frame{token: other}
    unsafe {
        assert(board_timer_wait() == 1)
        assert(board_probe(3) == 0)
    }
    rw := bind(view a, 0, 3)
    old_mapping := rw.handle
    unsafe {
        assert(board_probe(0) == 0)
        assert(board_timer_wait() == 2)
        assert(board_probe(5) == 0)
        assert(board_return(first) == -1)
    }
    unmap(move rw)
    unsafe {
        assert(board_timer_wait() == 3)
        assert(board_probe(4) == 0)
    }
    ro := bind(view a, 0, 1)
    unsafe {
        assert(board_timer_wait() == 4)
        assert(board_probe(1) == 0)
        assert(board_detach(old_mapping) == -1)
    }
    unmap(move ro)
    rx := bind(view a, 0, 5)
    unsafe {
        assert(board_timer_wait() == 5)
        assert(board_probe(2) == 42)
    }
    unmap(move rx)
    release(move a)
    release(move b)
    unsafe {
        assert(board_timer_wait() == 6)
        assert(board_probe(4) == 0)
    }
    fresh := Frame{token: unsafe { board_take(0) }}
    second := Frame{token: unsafe { board_take(1) }}
    assert(fresh.token != 0 && second.token != 0)
    assert(fresh.token != first && second.token != other)
    clean := bind(view fresh, 0, 1)
    right := bind(view second, 1, 3)
    unsafe {
        assert(board_timer_wait() == 7)
        assert(board_return(first) == -1)
        assert(board_return(other) == -1)
        assert(board_probe(6) == 0)
    }
    unmap(move right)
    unmap(move clean)
    release(move second)
    release(move fresh)
    unsafe {
        var tick: i32 = 7
        for tick < 70 {
            tick += 1
            assert(board_timer_wait() == tick)
        }
        assert(board_timer_stop() == 0)
        var drained: i32 = 0
        for drained < 64 {
            drained += 1
            assert(board_pop() == drained)
        }
        assert(board_pop() == -1)
        dropped := board_dropped()
        assert(drained + dropped == tick)
        tx := board_map(268435456, 1, 2)
        status := board_map(268435461, 1, 1)
        number(status, tx, tick)
        send(status, tx, 32)
        number(status, tx, drained)
        send(status, tx, 32)
        number(status, tx, dropped)
        send(status, tx, 10)
        return 0
    }
}
