@layout(C)
export struct Buffer[T, const N: usize] {
    export data: [N]T
}

export twice[const N: usize](n: usize) -> usize {
    return n * N
}
