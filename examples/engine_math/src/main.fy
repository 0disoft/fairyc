use std.engine as engine

export struct Particle {
    x: f32
    y: f32
    z: f32
    vx: f32
    vy: f32
    vz: f32
    ax: f32
    ay: f32
    az: f32
    dt: f32
}

export struct State {
    status: u32
    x: f32
    y: f32
    z: f32
    vx: f32
    vy: f32
    vz: f32
}

export integrate(p: Particle) -> State {
    vx := p.vx + p.ax * p.dt
    vy := p.vy + p.ay * p.dt
    vz := p.vz + p.az * p.dt
    return State{status: 0, x: p.x + vx * p.dt, y: p.y + vy * p.dt, z: p.z + vz * p.dt, vx: vx, vy: vy, vz: vz}
}

export struct Point {
    x: f32
    y: f32
    z: f32
}

export struct Transformed {
    status: u32
    x: f32
    y: f32
    z: f32
}

export transform(p: Point) -> Transformed {
    x := (p.x * 1.25 + p.y * 0.5) - p.z * 0.75 + 3.0
    y := (p.x * 0.25 - p.y * 2.0) + p.z * 0.125 + 4.0
    z := (p.x * 0.5 + p.y * 0.75) + p.z * 1.5 - 1.0
    return Transformed{status: 0, x: x, y: y, z: z}
}

main() -> i32 {
    zero := engine.Vec3{x: 0.0, y: 0.0, z: 0.0}
    one := engine.Vec3{x: 1.0, y: 1.0, z: 1.0}
    m := engine.Affine3{x: engine.Vec3{x: -2.0, y: 1.0, z: 0.0}, y: engine.Vec3{x: 0.0, y: 1.0, z: 0.0}, z: engine.Vec3{x: 0.0, y: 0.0, z: 1.0}, translation: one}
    b := engine.transform_bounds(m, engine.Aabb{low: zero, high: one})
    assert(b.low.x == -1.0 && b.high.x == 2.0)
    assert(b.low.y == 1.0 && b.high.z == 2.0)
    assert(engine.transform(m, one).x == 0.0)
    assert(engine.advance(zero, one, 0.5).x == 0.5)
    assert(engine.transform(engine.compose(m, m), one).x == 3.0)
    particle := engine.integrate(engine.Particle{position: zero, velocity: one}, one, 0.5)
    assert(particle.position.x == 0.75 && particle.velocity.z == 1.5)
    left := engine.Plane{normal: engine.Vec3{x: 1.0, y: 0.0, z: 0.0}, offset: -2.0}
    right := engine.Plane{normal: engine.Vec3{x: -1.0, y: 0.0, z: 0.0}, offset: 5.0}
    bottom := engine.Plane{normal: engine.Vec3{x: 0.0, y: 1.0, z: 0.0}, offset: 0.0}
    top := engine.Plane{normal: engine.Vec3{x: 0.0, y: -1.0, z: 0.0}, offset: 5.0}
    near := engine.Plane{normal: engine.Vec3{x: 0.0, y: 0.0, z: 1.0}, offset: 0.0}
    far := engine.Plane{normal: engine.Vec3{x: 0.0, y: 0.0, z: -1.0}, offset: 5.0}
    f := engine.Frustum{left: left, right: right, bottom: bottom, top: top, near: near, far: far}
    assert(engine.visible(f, b))
    assert(!engine.visible(f, engine.Aabb{low: zero, high: one}))
    beyond := engine.Vec3{x: 3.0, y: 1.0, z: 6.0}
    assert(!engine.visible(f, engine.Aabb{low: beyond, high: beyond}))
    return 0
}
