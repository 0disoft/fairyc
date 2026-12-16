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
