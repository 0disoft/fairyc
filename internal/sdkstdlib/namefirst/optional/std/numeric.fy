/// Ordered addition with ordinary i32 overflow checks.
export sum_i32(data: view []i32) -> i32 {
    var total := 0
    for i in 0..data.len {
        total += data[i]
    }
    return total
}

export min_i32(data: view []i32) -> option[i32] {
    if data.len == 0 { return .none }
    var best := data[0]
    for i in 1..data.len {
        if data[i] < best { best = data[i] }
    }
    return .some(best)
}

export max_i32(data: view []i32) -> option[i32] {
    if data.len == 0 { return .none }
    var best := data[0]
    for i in 1..data.len {
        if data[i] > best { best = data[i] }
    }
    return .some(best)
}

export dot_i32(a: view []i32, b: view []i32) -> result[i32, u32] {
    if a.len != b.len { return .err(1) }
    var total := 0
    for i in 0..a.len { total += a[i] * b[i] }
    return .ok(total)
}

export sum_f32(data: view []f32) -> f32 {
    var total: vec[4, f32] = simd.splat(0.0)
    for i in 0..data.len {
        x: vec[4, f32] = simd.splat(data[i])
        total = simd.add(total, x)
    }
    return simd.extract(total, 0)
}

export dot_f32(a: view []f32, b: view []f32) -> result[f32, u32] {
    if a.len != b.len { return .err(1) }
    var total: vec[4, f32] = simd.splat(0.0)
    for i in 0..a.len {
        x: vec[4, f32] = simd.splat(a[i])
        y: vec[4, f32] = simd.splat(b[i])
        total = simd.add(total, simd.mul(x, y))
    }
    return .ok(simd.extract(total, 0))
}

export min_f32(data: view []f32) -> option[f32] {
    if data.len == 0 { return .none }
    var best := data[0]
    for i in 1..data.len {
        if data[i] < best { best = data[i] }
    }
    return .some(best)
}

export max_f32(data: view []f32) -> option[f32] {
    if data.len == 0 { return .none }
    var best := data[0]
    for i in 1..data.len {
        if data[i] > best { best = data[i] }
    }
    return .some(best)
}

export sum_f64(data: view []f64) -> f64 {
    var total: vec[2, f64] = simd.splat(0.0)
    for i in 0..data.len {
        x: vec[2, f64] = simd.splat(data[i])
        total = simd.add(total, x)
    }
    return simd.extract(total, 0)
}

export dot_f64(a: view []f64, b: view []f64) -> result[f64, u32] {
    if a.len != b.len { return .err(1) }
    var total: vec[2, f64] = simd.splat(0.0)
    for i in 0..a.len {
        x: vec[2, f64] = simd.splat(a[i])
        y: vec[2, f64] = simd.splat(b[i])
        total = simd.add(total, simd.mul(x, y))
    }
    return .ok(simd.extract(total, 0))
}

export min_f64(data: view []f64) -> option[f64] {
    if data.len == 0 { return .none }
    var best := data[0]
    for i in 1..data.len {
        if data[i] < best { best = data[i] }
    }
    return .some(best)
}

export max_f64(data: view []f64) -> option[f64] {
    if data.len == 0 { return .none }
    var best := data[0]
    for i in 1..data.len {
        if data[i] > best { best = data[i] }
    }
    return .some(best)
}
