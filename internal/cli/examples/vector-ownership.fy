use std.vec as vectors
resource Item {
    id: i32
    drop {}
}
main() -> i32 {
    var items := vectors.empty@[Item]()
    x := Item { id: 42 }
    result := vectors.push@[Item](edit items, move x)
    assert((move result).is_ok)
    return 0
}
