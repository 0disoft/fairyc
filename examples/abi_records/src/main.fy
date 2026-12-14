@layout(C)
struct Header {
    id: u32
    flags: u16
    length: u16
}

@layout(C)
struct Packet {
    header: Header
    time: i64
}

@layout(C)
struct Envelope {
    packet: Packet
    values: [2]i32
}

stamp(p: Packet) -> Packet {
    return Packet { header: p.header, time: p.time + 1 }
}

update(e: Envelope) -> Envelope {
    return Envelope { packet: stamp(e.packet), values: e.values }
}

main() -> i32 {
    header := Header { id: 17, flags: 3, length: 2 }
    packet := Packet { header: header, time: 41 }
    e := Envelope { packet: packet, values: [7, 9] }
    result := update(e)
    assert(result.packet.time == 42)
    assert(result.packet.header.id == 17)
    return 0
}
