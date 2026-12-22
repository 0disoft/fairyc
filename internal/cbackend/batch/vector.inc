#if defined(__FAST_MATH__) || defined(__wasm_relaxed_simd__) || defined(_M_FP_FAST)
#error Fairy batch SIMD requires strict binary32 compilation
#endif
#if defined(__clang__)
#pragma clang fp contract(off)
#elif defined(__GNUC__)
#pragma GCC optimize ("fp-contract=off")
#elif defined(_MSC_VER)
#pragma float_control(precise, on)
#pragma fp_contract(off)
#endif

#define FY_VECTOR_ROWS 1
#if defined(__wasm_simd128__)
#include <wasm_simd128.h>
typedef v128_t fy_vec;
#define fy_splat wasm_f32x4_splat
#define fy_add wasm_f32x4_add
#define fy_sub wasm_f32x4_sub
#define fy_mul wasm_f32x4_mul
#define fy_div wasm_f32x4_div
#elif defined(__SSE2__) || defined(_M_X64)
#include <xmmintrin.h>
typedef __m128 fy_vec;
#define fy_splat _mm_set1_ps
#define fy_add _mm_add_ps
#define fy_sub _mm_sub_ps
#define fy_mul _mm_mul_ps
#define fy_div _mm_div_ps
#else
#error Compile this batch with SSE2 or -msimd128, or emit a scalar bundle
#endif

static inline fy_vec fy_load4(const unsigned char *src) {
    fy_vec v;
    memcpy(&v, src, 16);
    return v;
}
static inline void fy_store4(unsigned char *dst, fy_vec v) {
    memcpy(dst, &v, 16);
}
