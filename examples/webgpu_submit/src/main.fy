resource Encoder {
    instances: i32
    x: i32
    y: i32
    drop {}
}

@effects(submit)
submit(encoder: Encoder) -> [22]i32 {
    n := encoder.instances
    // XYWH buffer, texture, sprite pipeline, RGB binding, instance range, finish.
    return [1, n, encoder.x, encoder.y, 8, 8, 40, 10, 5, 7,
            2, 64, 64, 3, 4, 0, 255, 0, 5, 0, n, 6]
}

@effects(submit)
export encode() -> [22]i32 {
    encoder := Encoder{instances: 2, x: 7, y: 20}
    return submit(move encoder)
}
