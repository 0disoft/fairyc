@ffi_unchecked
extern C inputs() -> *i32
@ffi_unchecked
extern C outputs() -> *i32
@ffi_unchecked
extern C floats() -> *f32
@ffi_unchecked
extern C text_buffer() -> *u8
extern C length() -> usize
extern C begin_case(id: i32)
extern C end_case(value: i32)
extern C end_search(index: usize)

unsafe integer(a: *i32, n: usize) -> i32 {
    var i: usize = 0
    var sum := 0
    for i < n {
        sum += a[i] * 3 + 1
        i += 1
    }
    return sum
}

unsafe search(a: *u8, n: usize) -> usize {
    var i: usize = 0
    for i < n {
        if a[i] == 10 { return i }
        i += 1
    }
    return 0
}

unsafe vector_sum(a: *i32, n: usize) -> i32 {
    var i: usize = 0
    var sum: vec[4, i32] = simd.splat(0)
    for i < n {
        sum = sum + simd.load_unaligned_i32x4(ptr_offset(a, i))
        i += 4
    }
    return simd.reduce_add(sum)
}

unsafe invert(a: *i32, b: *i32, n: usize) {
    var i: usize = 0
    for i < n {
        b[i] = 255 - a[i]
        i += 1
    }
}

unsafe branches(a: *i32, n: usize) -> i32 {
    var i: usize = 0
    var score := 0
    for i < n {
        if a[i] < 85 {
            score += 3
        } else {
            if a[i] < 170 { score -= 1 } else { score += 1 }
        }
        i += 1
    }
    return score
}

main() -> i32 {
    unsafe {
        a := inputs()
        b := outputs()
        x := floats()
        text := text_buffer()
        n := length()
        assert(n > 0 && n <= 1048576 && n % 4 == 0)
        begin_case(0)
        end_case(integer(a, n))
        begin_case(1)
        simd.scale_f32(x, n, 2.5)
        end_case(0)
        begin_case(2)
        mem.copy_raw(b, a, n * 4)
        end_case(0)
        begin_case(3)
        end_search(search(text, n))
        begin_case(4)
        end_case(vector_sum(a, n))
        begin_case(5)
        invert(a, b, n)
        end_case(0)
        begin_case(6)
        end_case(branches(a, n))
    }
    return 0
}
