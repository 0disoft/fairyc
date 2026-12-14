use std.vec as vectors
main() -> i32 {
    var items := vectors.empty@[i32]()
    result := vectors.push@[i32](edit items, 42)
    assert(result.is_ok)
    assert(vectors.len@[i32](view items) == 1)
    return 0
}
