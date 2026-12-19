/* Separate reference executable. Reuse the input generator and clock. */
#include "measure.c"

#if defined(__x86_64__)
#include <immintrin.h>

__attribute__((target("avx2"), noinline))
static size_t assembly_search(const uint8_t *p, size_t n) {
    __m256i needle = _mm256_set1_epi8(10);
    size_t i = 0;
    for (; n-i >= 32; i += 32) {
        unsigned mask;
        __m256i cmp;
        __asm__ volatile("vpcmpeqb %2, %3, %1\n\tvpmovmskb %1, %0"
                         : "=r"(mask), "=&x"(cmp)
                         : "m"(*(const __m256i_u *)(p+i)), "x"(needle));
        if (mask) return i + __builtin_ctz(mask);
    }
    for (; i<n; ++i) if (p[i]==10) return i;
    return n;
}

__attribute__((target("avx512f,avx512bw"), noinline))
static size_t search512(const uint8_t *p, size_t n) {
    const __m512i needle = _mm512_set1_epi8(10);
    size_t i = 0;
    for (; n-i >= 64; i += 64) {
        uint64_t hits = _mm512_cmpeq_epi8_mask(_mm512_loadu_si512(p+i), needle);
        if (hits) return i + __builtin_ctzll(hits);
    }
    for (; i<n; ++i) if (p[i]==10) return i;
    return n;
}
#elif defined(__aarch64__)
#include <arm_sve.h>
#include <sys/auxv.h>
#include <asm/hwcap.h>

#define SVE_SEARCH(NAME, FEATURE, MATCH) \
__attribute__((target(FEATURE), noinline)) \
static size_t NAME(const uint8_t *p, size_t n) { \
    for (size_t i=0; i<n; i+=svcntb()) { \
        svbool_t active = svwhilelt_b8((uint64_t)i, (uint64_t)n); \
        svuint8_t block = svld1_u8(active, p+i); \
        svbool_t hits = MATCH(active, block, svdup_u8(10)); \
        if (svptest_any(active, hits)) \
            return i + svcntp_b8(active, svbrkb_z(active, hits)); \
    } \
    return n; \
}
SVE_SEARCH(search_sve, "+sve", svcmpeq_u8)
SVE_SEARCH(search_sve2, "+sve2", svmatch_u8)
#elif defined(__riscv) && __riscv_xlen == 64
#include <sys/auxv.h>

__attribute__((noinline))
static size_t search_rvv(const uint8_t *p, size_t n) {
    for (size_t i=0; i<n;) {
        size_t vl;
        long hit;
        __asm__ volatile(
            ".option push\n\t.option arch,+v\n\t"
            "vsetvli %0, %2, e8,m1,ta,ma\n\t"
            "vle8.v v1, (%3)\n\tvmseq.vi v0, v1, 10\n\t"
            "vfirst.m %1, v0\n\t.option pop"
            : "=&r"(vl), "=r"(hit) : "r"(n-i), "r"(p+i) : "v0","v1","memory");
        if (hit >= 0) return i + (size_t)hit;
        i += vl;
    }
    return n;
}
#endif

typedef size_t (*kernel)(const uint8_t *, size_t);
static size_t scalar_search(const uint8_t *p, size_t n) {
    for (size_t i=0; i<n; ++i) if (p[i]==10) return i;
    return n;
}

static kernel select_kernel(const char *mode) {
    if (!strcmp(mode,"scalar")) return scalar_search;
#if defined(__x86_64__)
    if (!strcmp(mode,"asm") && __builtin_cpu_supports("avx2")) return assembly_search;
    if (!strcmp(mode,"avx512bw") && __builtin_cpu_supports("avx512f") &&
        __builtin_cpu_supports("avx512bw")) return search512;
#elif defined(__aarch64__)
    if (getauxval(AT_HWCAP) & HWCAP_SVE) {
        if (!strcmp(mode,"sve")) return search_sve;
        if (!strcmp(mode,"sve2") && (getauxval(AT_HWCAP2) & HWCAP2_SVE2)) return search_sve2;
    }
#elif defined(__riscv) && __riscv_xlen == 64
    if (!strcmp(mode,"rvv") && (getauxval(AT_HWCAP) & (1UL << ('V'-'A')))) return search_rvv;
#endif
    return NULL;
}

int main(int argc, char **argv) {
    if (argc!=2) return 2;
    inputs();
    kernel search = select_kernel(argv[1]);
    if (!search && strcmp(argv[1],"libc")) return 77;
    /* Match the preceding timed work to warm the same buffers. */
    begin_case(0);
    int32_t total=0;
    for (size_t i=0;i<N;i++) total+=3*src[i]+1;
    end_case(total);
    begin_case(1);
    for (size_t i=0;i<N;i++) values[i]*=2.5f;
    end_case(0);
    begin_case(2);
    memcpy(dst,src,sizeof(dst));
    end_case(0);
    begin_case(3);
    if (search) {
        end_search(search(text,N));
        return 0;
    }
    const uint8_t *p=memchr(text,10,N);
    end_search(p ? (uintptr_t)(p-text) : N);
    return 0;
}
