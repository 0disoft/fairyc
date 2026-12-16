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
#endif

int main(int argc, char **argv) {
    if (argc!=2) return 2;
    inputs();
    const int use_asm = strcmp(argv[1], "asm")==0;
#if defined(__x86_64__)
    if (use_asm && !__builtin_cpu_supports("avx2")) return 77;
#else
    if (use_asm) return 77;
#endif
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
#if defined(__x86_64__)
    if (use_asm) {
        end_search(assembly_search(text,N));
        return 0;
    }
#endif
    const uint8_t *p=memchr(text,10,N);
    if (!p) abort();
    end_search((uintptr_t)(p-text));
    return 0;
}
