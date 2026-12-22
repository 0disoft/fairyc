/// Row-major affine transforms. All intermediates round to binary32.
export struct Vec3 {
    x: f32
    y: f32
    z: f32
}

export struct Affine3 {
    x: Vec3
    y: Vec3
    z: Vec3
    translation: Vec3
}

export struct Aabb {
    low: Vec3
    high: Vec3
}

export struct Plane {
    normal: Vec3
    offset: f32
}

export struct Frustum {
    left: Plane
    right: Plane
    bottom: Plane
    top: Plane
    near: Plane
    far: Plane
}

export dot(a: Vec3, b: Vec3) -> f32 {
    return (a.x * b.x + a.y * b.y) + a.z * b.z
}

export advance(p: Vec3, v: Vec3, dt: f32) -> Vec3 {
    return Vec3{x: p.x + v.x * dt, y: p.y + v.y * dt, z: p.z + v.z * dt}
}

export transform(m: Affine3, p: Vec3) -> Vec3 {
    return Vec3{x: dot(m.x, p) + m.translation.x, y: dot(m.y, p) + m.translation.y, z: dot(m.z, p) + m.translation.z}
}

// Pick the support corner independently per axis. Negative scale and
// shear can make the extrema differ from both input diagonal corners.
corner(b: Aabb, axis: Vec3, upper: bool) -> Vec3 {
    x := if (axis.x >= 0.0) == upper { b.high.x } else { b.low.x }
    y := if (axis.y >= 0.0) == upper { b.high.y } else { b.low.y }
    z := if (axis.z >= 0.0) == upper { b.high.z } else { b.low.z }
    return Vec3{x: x, y: y, z: z}
}

extreme(m: Affine3, b: Aabb, upper: bool) -> Vec3 {
    x := dot(m.x, corner(b, m.x, upper)) + m.translation.x
    y := dot(m.y, corner(b, m.y, upper)) + m.translation.y
    z := dot(m.z, corner(b, m.z, upper)) + m.translation.z
    return Vec3{x: x, y: y, z: z}
}

export transform_bounds(m: Affine3, b: Aabb) -> Aabb {
    return Aabb{low: extreme(m, b, false), high: extreme(m, b, true)}
}

/// Inward normals. Reject only a box wholly outside a plane.
outside(p: Plane, b: Aabb) -> bool {
    return dot(p.normal, corner(b, p.normal, true)) + p.offset < 0.0
}

export visible(f: Frustum, b: Aabb) -> bool {
    return !(outside(f.left, b) || outside(f.right, b) || outside(f.bottom, b) ||
        outside(f.top, b) || outside(f.near, b) || outside(f.far, b))
}

export struct Particle {
    position: Vec3
    velocity: Vec3
}

/// Semi-implicit Euler: advance using the updated velocity.
export integrate(p: Particle, acceleration: Vec3, dt: f32) -> Particle {
    v := advance(p.velocity, acceleration, dt)
    return Particle{position: advance(p.position, v, dt), velocity: v}
}

row_product(row: Vec3, m: Affine3) -> Vec3 {
    x := row.x * m.x.x + row.y * m.y.x + row.z * m.z.x
    y := row.x * m.x.y + row.y * m.y.y + row.z * m.z.y
    z := row.x * m.x.z + row.y * m.y.z + row.z * m.z.z
    return Vec3{x: x, y: y, z: z}
}

/// Apply inner first, then outer. The composed coefficients round to f32.
export compose(outer: Affine3, inner: Affine3) -> Affine3 {
    return Affine3{x: row_product(outer.x, inner), y: row_product(outer.y, inner), z: row_product(outer.z, inner), translation: transform(outer, inner.translation)}
}
