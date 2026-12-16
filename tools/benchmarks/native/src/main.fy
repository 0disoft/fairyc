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

@cpu(auto)
search(a: *u8, n: usize) -> usize {
    var i: usize = 0
    needle: vec[32, u8] = simd.splat(10)
    unsafe {
        blocks := n - n % 128
        for i < blocks {
            base := ptr_offset(a, i)
            x := simd.equal(simd.load_unaligned_u8x32(base), needle)
            y := simd.equal(simd.load_unaligned_u8x32(ptr_offset(base, 32)), needle)
            z := simd.equal(simd.load_unaligned_u8x32(ptr_offset(base, 64)), needle)
            w := simd.equal(simd.load_unaligned_u8x32(ptr_offset(base, 96)), needle)
            if simd.mask_bits(simd.or(simd.or(x, y), simd.or(z, w))) != 0 { break }
            i += 128
        }
        end := n - n % 32
        for i < end {
            chunk := simd.load_unaligned_u8x32(ptr_offset(a, i))
            var hits := simd.mask_bits(simd.equal(chunk, needle))
            if hits != 0 {
                for hits & 1 == 0 {
                    hits = hits >> 1
                    i += 1
                }
                return i
            }
            i += 32
        }
        for i < n {
            if a[i] == 10 { return i }
            i += 1
        }
    }
    return n
}

@cpu(avx2)
vector_sum_avx2(a: *i32, n: usize) -> i32 {
    var i: usize = 0
    var sum: vec[8, i32] = simd.splat(0)
    unsafe {
        end := n - n % 8
        for i < end {
            sum = sum + simd.load_unaligned_i32x8(ptr_offset(a, i))
            i += 8
        }
        var total := simd.reduce_add(sum)
        for i < n {
            total += a[i]
            i += 1
        }
        return total
    }
}

@cpu(avx512f)
vector_sum_avx512(a: *i32, n: usize) -> i32 {
    var i: usize = 0
    var sum: vec[16, i32] = simd.splat(0)
    unsafe {
        end := n - n % 16
        for i < end {
            sum = sum + simd.load_unaligned_i32x16(ptr_offset(a, i))
            i += 16
        }
        if i < n {
            mask := simd.tail_mask_i32x16(n - i)
            sum = sum + simd.masked_load_i32x16(ptr_offset(a, i), mask)
        }
    }
    return simd.reduce_add(sum)
}

unsafe vector_sum(a: *i32, n: usize) -> i32 {
    if cpu.has(avx512f) { return vector_sum_avx512(a, n) }
    if cpu.has(avx2) { return vector_sum_avx2(a, n) }
    var i: usize = 0
    var sum: vec[4, i32] = simd.splat(0)
    end := n - n % 4
    for i < end {
        sum = sum + simd.load_unaligned_i32x4(ptr_offset(a, i))
        i += 4
    }
    var total := simd.reduce_add(sum)
    for i < n {
        total += a[i]
        i += 1
    }
    return total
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
        assert(n > 0 && n <= 1048576)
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
