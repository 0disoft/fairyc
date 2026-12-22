export struct Particle {
    x: i32
    velocity: i32
}

export struct State {
    status: u32
    x: i32
}

export advance(p: Particle) -> State {
    if p.velocity < 0 {
        return State{status: 6, x: p.x}
    }
    var x := p.x + p.velocity
    for step in 0..96 {
        x = (x * 31 + p.velocity) % 1000003
    }
    return State{status: 0, x: x}
}
