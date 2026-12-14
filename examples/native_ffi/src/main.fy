@layout(C)
struct Packet {
    id: i64
    count: i64
    checksum: i64
}

extern C {
    update(packet: Packet, value: borrow *i32) -> Packet
}

main() -> i32 {
    var value: i32 = 40
    packet := Packet { id: 5, count: 3, checksum: 0 }
    unsafe {
        p := edit value as *i32
        result := update(packet, p)
        assert(result.checksum == 8)
        assert(*p == 42)
    }
    return 0
}
