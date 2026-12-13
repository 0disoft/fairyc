@layout(C)
struct Pair {
    x: i32
    y: i32
}

step(p: Pair) -> Pair {
    return Pair { x: p.y, y: p.x + p.y }
}

fib(n: i32) -> i32 {
    var p := Pair { x: 0, y: 1 }
    var i := 0
    for i < n {
        p = step(p)
        i += 1
    }
    return p.x
}

main() -> i32 {
    assert(fib(10) == 55)
    return fib(8) * 2
}
