@ffi_unchecked
extern C data() -> *u8
extern C verify(n: usize) -> i32
main() -> i32 {
    unsafe {
        p := data()
        simd.add_sat_u8(p, 131, 9)
        simd.add_sat_even_u8(p, 131, 1)
        return verify(simd.lanes_u8())
    }
}
