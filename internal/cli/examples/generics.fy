identity[T](value: T) -> T {
    return value
}

main() -> i32 {
    return identity@[i32](42) - 42
}
