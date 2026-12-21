export move_axis(x: i32, delta: i32) -> i32 {
    return x + delta
}

@effects(device)
export timer(value: edit u32) {
    unsafe {
        p := value as *u32
        mem.volatile_write@[u32](p, 42)
    }
}

main() -> i32 {
    var value: u32 = 0
    timer(edit value)
    assert(value == 42)
    assert(move_axis(10, -3) == 7)
    return 0
}
