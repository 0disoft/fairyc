extern C board_check(value: borrow *i64) -> i32

main() -> i32 {
    when target.os == none {
        var value: i64 = 1
        unsafe {
            p := edit value as *i64
            mem.zero(p, 8)
            assert(*p == 0)
            *p = 42
            return board_check(p)
        }
    } else {
        return 1
    }
}
