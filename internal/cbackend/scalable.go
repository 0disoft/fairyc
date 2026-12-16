package cbackend

// Scalable temporaries never cross the C ABI. Each call queries the current
// thread's vector length, including after a change of Linux vector state.
const scalableSupport = `
#if defined(__riscv) && __GNUC__ >= 15
__attribute__((target("arch=+v"),noinline))
static uintptr_t fy_rvv_lanes(void) { return __riscv_vsetvlmax_e8m1(); }

__attribute__((target("arch=+v"),noinline))
static void fy_rvv_add(uint8_t *p, uintptr_t n, uint8_t k, int stride) {
    uintptr_t left = stride == 1 ? n : n/2 + n%2;
    while (left) {
        size_t vl = __riscv_vsetvl_e8m1(left);
        vuint8m1_t x;
        if (stride==1) x=__riscv_vle8_v_u8m1(p,vl);
        else x=__riscv_vlse8_v_u8m1(p,2,vl);
        x=__riscv_vsaddu_vx_u8m1(x,k,vl);
        if (stride==1) __riscv_vse8_v_u8m1(p,x,vl);
        else __riscv_vsse8_v_u8m1(p,2,x,vl);
        left-=vl;
        if (left) p+=vl*stride;
    }
}
#endif
#if defined(__linux__) && defined(__aarch64__) && defined(__has_include)
#if __has_include(<arm_sve.h>)
#define FY_SVE_KERNELS 1
#include <arm_sve.h>
__attribute__((target("+sve"),noinline))
static uintptr_t fy_sve_lanes(void){ return svcntb(); }

__attribute__((target("+sve"),noinline))
static void fy_sve_scale(float *p, uintptr_t n, float k) {
    while (n) {
        svbool_t active = svwhilelt_b32_u64(0,n);
        svfloat32_t x = svld1_f32(active,p);
        svst1_f32(active,p,svmul_n_f32_x(active,x,k));
        if (n <= svcntw()) break;
        p += svcntw(); n -= svcntw();
    }
}

__attribute__((target("+sve2"),noinline))
static void fy_sve2_add(uint8_t *p, uintptr_t n, uint8_t k) {
    while (n) {
        svbool_t active = svwhilelt_b8_u64(0,n);
        svuint8_t x = svld1_u8(active,p);
        svst1_u8(active,p,svqadd_n_u8_x(active,x,k));
        if (n <= svcntb()) break;
        p += svcntb(); n -= svcntb();
    }
}
#endif
#endif
`

const scalableFunctions = `
FY_KERNEL uintptr_t fy_lanes_u8(void) {
#if defined(FY_SVE_KERNELS)
    if (FY_HAS_SVE) return fy_sve_lanes();
#elif defined(__riscv) && __GNUC__ >= 15
    if (FY_HAS_RVV) return fy_rvv_lanes();
#endif
    return 1;
}

FY_KERNEL void fy_add_sat_even_u8(uint8_t *p, uintptr_t n, uint8_t k) {
    if (!n) return;
    if (!p) abort();
#if defined(__riscv) && __GNUC__ >= 15
    if (FY_HAS_RVV) { fy_rvv_add(p,n,k,2); return; }
#endif
    for (uintptr_t i=0;i<n/2+n%2;i++) {
        unsigned sum = (unsigned)p[2*i]+k;
        p[2*i] = sum>255 ? 255 : (uint8_t)sum;
    }
}

FY_KERNEL void fy_add_sat_u8(uint8_t *p, uintptr_t n, uint8_t k) {
    if (!n) return;
    if (!p) abort();
#if defined(FY_SVE_KERNELS)
    if (FY_HAS_SVE2) { fy_sve2_add(p,n,k); return; }
#elif defined(__riscv) && __GNUC__ >= 15
    if (FY_HAS_RVV) { fy_rvv_add(p,n,k,1); return; }
#endif
    for (uintptr_t i=0;i<n;i++) {
        unsigned sum = (unsigned)p[i]+k;
        p[i] = sum>255 ? 255 : (uint8_t)sum;
    }
}
`
