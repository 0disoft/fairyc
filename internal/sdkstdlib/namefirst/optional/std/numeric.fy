/// Ordered addition with ordinary i32 overflow checks.
export sum_i32(data: view []i32) -> i32 {
    var total := 0
    for i in 0..data.len {
        total += data[i]
    }
    return total
}
