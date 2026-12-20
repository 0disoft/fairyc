@layout(C)
struct Header {
    tag: u8
    data: *void
    len: usize
}

@layout(C)
struct Frame {
    marker: u8
    header: Header
    stamp: i64
    lanes: [3]u32
}

@layout(C)
struct Sprite {
    x: i32
    y: i32
    width: i32
    height: i32
}
