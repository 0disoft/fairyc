extern C board_count() -> usize
extern C board_check(value: borrow *i64) -> i32

main() -> i32 {
    var a: i64 = 0
    var b: i64 = 0
    unsafe {
        n := board_count()
        assert(n == 8)
        p := edit a as *i64
        q := edit b as *i64
        var empty: *i64 = null
        mem.zero(empty, 0)
        mem.set(empty, 1, 0)
        mem.copy_raw(empty, empty, 0)
        mem.move(empty, empty, 0)
        assert(mem.compare(empty, empty, 0) == 0)
        mem.set(p, 255, n)
        mem.copy_raw(q, p, n)
        assert(*q == -1)
        assert(mem.compare(p, q, n) == 0)
        mem.zero(p, n)
        assert(*p == 0)
        assert(mem.compare(p, q, n) == -1)
        assert(mem.compare(q, p, n) == 1)
        *p = 42
        next := ptr_byte_offset(p, 1)
        mem.move(next, p, 7)
        assert(*p == 10794)
        mem.move(p, next, 7)
        assert(*p == 42)
        return board_check(p)
    }
}
