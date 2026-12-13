@layout(C)
struct Header {
    code: u8
    size: u32
}
const square(n: usize) -> usize {
    return n * n
}
const N: usize = square(2)
static_assert(size_of(Header) == 8)
static_assert(align_of(Header) == N)
static_assert(offset_of(Header, size) == 4)
static_assert(field_count(Header) == 2)
struct Buffer[T, const N: usize] {
    data: [N]T
}
struct Point {
    x: i32
    y: i32
}
last[const N: usize](data: view []i32) -> i32 {
    return data[N - 1]
}
resource Box[T] {
    value: T
    drop {}
}

export answer() -> i32 {
    data: [N]i32 = [10, 20, 30, 40]
    assert(data[3] == 40)
    b := Buffer[i32, 3] { data: [10, 20, 30] }
    p := SoA[Point, 2] { x: [10, 12], y: [30, 40] }
    box := Box[i32] { value: last@[3](view b.data) + p.x[1] }
    return box.value
}

export profile() -> i32 {
    when target.has(rv64gc) {
        return 64
    } else {
        return 42
    }
}

main() {
    assert(answer() == 42)
}
