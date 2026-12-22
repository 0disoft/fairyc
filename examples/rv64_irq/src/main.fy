extern C board_map(address: usize, width: usize, rights: usize) -> usize
extern C board_read(handle: usize) -> i32
extern C board_write(handle: usize, value: i32) -> i32
extern C board_timer_wait() -> i32
extern C board_timer_stop() -> i32
extern C board_pop() -> i32
extern C board_dropped() -> i32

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
    unsafe {
        assert(board_read(1) == -1)
        assert(board_write(2, 88) == -1)
        assert(board_map(268435457, 1, 2) == 0)
        assert(board_map(268435456, 4, 2) == 0)
        assert(board_map(268435461, 1, 2) == 0)
        assert(board_map(268435456, 1, 1) == 0)
        tx := board_map(268435456, 1, 2)
        status := board_map(268435461, 1, 1)
        assert(tx != 0 && status != 0)
        assert(board_read(tx) == -1)
        assert(board_write(status, 88) == -1)
        assert(board_write(tx, 256) == -1)
        send(status, tx, 73)
        send(status, tx, 82)
        send(status, tx, 81)
        send(status, tx, 10)
        for {
            flags := board_read(status)
            assert(flags >= 0)
            if (flags / 64) % 2 == 1 { break }
        }

        assert(board_timer_wait() == 1)
        assert(board_pop() == 1)
        var tick: i32 = 1
        for tick < 100000 {
            first := tick + 1
            for tick < first + 99 && tick < 100000 {
                tick += 1
                assert(board_timer_wait() == tick)
            }
            var expected: i32 = first
            for expected < first + 64 {
                assert(board_pop() == expected)
                expected += 1
            }
            assert(board_pop() == -1)
        }
        assert(board_timer_stop() == 0)
        dropped := board_dropped()
        assert(dropped == 35999)
        number(status, tx, tick)
        send(status, tx, 32)
        number(status, tx, dropped)
        send(status, tx, 10)
        return 0
    }
}
