resource Packet {
    id: i32
    drop {}
}

process(packet: Packet) {
    assert(packet.id == 42)
}

verify(value: view i32) {
    assert(*value == 42)
}

increment(value: edit i32) {
    *value = *value + 1
}

main() -> i32 {
    var left := 41
    var right := 41
    packet := Packet { id: 42 }
    parallel {
        spawn increment(edit left)
        spawn increment(edit right)
        spawn process(move packet)
    }
    parallel {
        spawn verify(view left)
        spawn verify(view left)
        spawn verify(view right)
    }
    var counter := atomic.new(0)
    parallel {
        spawn atomic.fetch_add(edit counter, 19, relaxed)
        spawn atomic.fetch_add(edit counter, 23, relaxed)
    }
    assert(atomic.load(view counter, acquire) == 42)
    assert(left == 42)
    assert(right == 42)
    return 0
}
