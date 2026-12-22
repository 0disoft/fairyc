export struct Motion {
    x: i32
    y: i32
    dx: i32
    dy: i32
}

export struct Position {
    status: u32
    x: i32
    y: i32
}

export move_row(m: Motion) -> Position {
    x := (m.x as i64) + (m.dx as i64)
    y := (m.y as i64) + (m.dy as i64)
    if x > 2147483647 || x < -2147483648 || y > 2147483647 || y < -2147483648 {
        return Position{status: 6, x: m.x, y: m.y}
    }
    return Position{status: 0, x: m.x + m.dx, y: m.y + m.dy}
}

export struct Box {
    low: [2]f32
    high: [2]f32
}

export struct Visibility {
    status: u32
    visible: u32
}

export cull(b: Box) -> Visibility {
    if !(b.low[0] <= b.high[0] && b.low[1] <= b.high[1]) {
        return Visibility{status: 7, visible: 0}
    }
    if b.high[0] < 0.0 || b.high[1] < 0.0 || b.low[0] > 640.0 || b.low[1] > 480.0 {
        return Visibility{status: 0, visible: 0}
    }
    return Visibility{status: 0, visible: 1}
}

// Exercise compiler-generated arithmetic traps as well as explicit status.
export checked_row(m: Motion) -> Position {
    return Position{status: 0, x: m.x + m.dx, y: m.y + m.dy}
}

// Closed AABBs in the orthographic camera's clip space.
export struct Bounds3 {
    x: f32
    y: f32
    z: f32
    radius: f32
}

export cull3(b: Bounds3) -> Visibility {
    if !(b.radius >= 0.0 && b.x == b.x && b.y == b.y && b.z == b.z) {
        return Visibility{status: 7, visible: 0}
    }
    if b.x + b.radius < -1.0 || b.x - b.radius > 1.0 ||
       b.y + b.radius < -1.0 || b.y - b.radius > 1.0 ||
       b.z + b.radius < 0.0 || b.z - b.radius > 1.0 {
        return Visibility{status: 0, visible: 0}
    }
    return Visibility{status: 0, visible: 1}
}
