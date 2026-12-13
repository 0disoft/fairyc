package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/mir"
)

func emitCPUAttribute(out *strings.Builder, feature string) {
	switch feature {
	case "avx2":
		out.WriteString("\n#if defined(__x86_64__)\n__attribute__((target(\"avx2\"),noinline))\n#endif\n")
	case "rvv":
		out.WriteString("\n#if defined(__riscv) && __GNUC__ >= 15\n__attribute__((target(\"arch=+v\"),noinline))\n#endif\n")
	}
}

func emitHardware(out *strings.Builder, op mir.Operation, args [3]string) error {
	dst := fmt.Sprintf("fy_l_%d", op.DestinationLocal)
	a, b, c := args[0], args[1], args[2]
	switch op.Operator {
	case "cpu::has.avx2", "cpu::has.rvv", "cpu::has.sse2", "cpu::has.neon":
		fmt.Fprintf(out, "    %s = FY_HAS_%s;\n", dst, strings.ToUpper(strings.TrimPrefix(op.Operator, "cpu::has.")))
	case "cpu::cache_line":
		out.WriteString("    { long line = 0;\n#ifdef _SC_LEVEL1_DCACHE_LINESIZE\n    line = sysconf(_SC_LEVEL1_DCACHE_LINESIZE);\n#endif\n")
		fmt.Fprintf(out, "    %s = line > 0 ? (uintptr_t)line : 0; }\n", dst)
	case "cpu::aligned":
		fmt.Fprintf(out, "    { uintptr_t align = %s; %s = align && !(align & (align-1)) && (%s).length && !((uintptr_t)(%s).data & (align-1)); }\n", b, dst, a, a)
	case "cpu::prefetch":
		fmt.Fprintf(out, "    if ((uintptr_t)(%s) < (%s).length) __builtin_prefetch((%s).data + (%s), 0, 3);\n", b, a, a, b)
	case "simd::sum", "thread::sum":
		name := "fy_sum"
		if op.Operator == "thread::sum" {
			name = "fy_thread_sum"
		}
		fmt.Fprintf(out, "    %s = %s((%s).data, (%s).length);\n", dst, name, a, a)
	default:
		// ValidMemory already checked the operation, pointer permission and orders.
		name, orders, _ := strings.Cut(op.Operator, ".")
		order, failure, _ := strings.Cut(orders, ".")
		mo := "__ATOMIC_" + strings.ToUpper(order)
		if name != "atomic::fence" {
			fmt.Fprintf(out, "    if (!(%s) || ((uintptr_t)(%s) & 3u)) abort();\n", a, a)
		}
		switch name {
		case "atomic::load":
			fmt.Fprintf(out, "    %s = __atomic_load_n(%s, %s);\n", dst, a, mo)
		case "atomic::store":
			fmt.Fprintf(out, "    __atomic_store_n(%s, %s, %s);\n", a, b, mo)
		case "atomic::fence":
			fmt.Fprintf(out, "    __atomic_thread_fence(%s);\n", mo)
		case "atomic::compare_exchange":
			fmt.Fprintf(out, "    { uint32_t expected = %s; %s = __atomic_compare_exchange_n(%s, &expected, %s, 0, %s, __ATOMIC_%s); }\n", b, dst, a, c, mo, strings.ToUpper(failure))
		case "atomic::exchange":
			fmt.Fprintf(out, "    %s = __atomic_exchange_n(%s, %s, %s);\n", dst, a, b, mo)
		case "atomic::fetch_add", "atomic::fetch_sub", "atomic::fetch_and", "atomic::fetch_or", "atomic::fetch_xor":
			fmt.Fprintf(out, "    %s = __atomic_%s(%s, %s, %s);\n", dst, strings.TrimPrefix(name, "atomic::"), a, b, mo)
		default:
			return fmt.Errorf("unknown hardware intrinsic")
		}
	}
	return nil
}

const cpuSupport = `
#include <unistd.h>
#if defined(__x86_64__)
#define FY_HAS_AVX2 (!!__builtin_cpu_supports("avx2"))
#define FY_HAS_SSE2 1
#else
#define FY_HAS_AVX2 0
#define FY_HAS_SSE2 0
#endif
#if defined(__aarch64__)
#define FY_HAS_NEON 1
#else
#define FY_HAS_NEON 0
#endif
#if defined(__riscv) && __GNUC__ >= 15
#include <sys/auxv.h>
#define FY_HAS_RVV ((getauxval(AT_HWCAP) & (1UL << ('V'-'A'))) != 0)
#else
#define FY_HAS_RVV 0
#endif
`

const sumSupport = `
#if defined(__x86_64__)
#include <immintrin.h>
__attribute__((target("avx2"),noinline))
static uintptr_t fy_sum_avx2(const uint8_t *p, uintptr_t n) {
    __m256i sums = _mm256_setzero_si256();
    while (n >= 32) {
        __m256i data = _mm256_loadu_si256((const __m256i *)p);
        sums = _mm256_add_epi64(sums, _mm256_sad_epu8(data, _mm256_setzero_si256()));
        p += 32; n -= 32;
    }
    uint64_t lanes[4];
    memcpy(lanes, &sums, sizeof lanes);
    uintptr_t total = lanes[0]+lanes[1]+lanes[2]+lanes[3];
    while (n--) total += *p++;
    return total;
}
#elif defined(__riscv) && __GNUC__ >= 15
#include <riscv_vector.h>
__attribute__((target("arch=+v"),noinline))
static uintptr_t fy_sum_rvv(const uint8_t *p, uintptr_t n) {
    uintptr_t total = 0;
    while (n) {
        /* Bound each widening reduction to 256 * 255, even at large VLEN. */
        size_t vl = __riscv_vsetvl_e8m1(n > 256 ? 256 : n);
        vuint8m1_t x = __riscv_vle8_v_u8m1(p, vl);
        vuint16m1_t zero = __riscv_vmv_v_x_u16m1(0, 1);
        total += __riscv_vmv_x_s_u16m1_u16(__riscv_vwredsumu_vs_u8m1_u16m1(x, zero, vl));
        p += vl; n -= vl;
    }
    return total;
}
#endif
static inline uintptr_t fy_sum(const uint8_t *p, uintptr_t n) {
#if defined(__x86_64__)
    if (FY_HAS_AVX2) return fy_sum_avx2(p,n);
#elif defined(__riscv) && __GNUC__ >= 15
    if (FY_HAS_RVV) return fy_sum_rvv(p,n);
#endif
    uintptr_t total = 0;
    while (n--) total += *p++;
    return total;
}
`

const threadSupport = `
#include <pthread.h>
typedef struct { const uint8_t *p; uintptr_t n, sum; } fy_sum_job;
static void *fy_sum_worker(void *arg) {
    fy_sum_job *job = (fy_sum_job *)arg;
    job->sum = fy_sum(job->p,job->n);
    return NULL;
}
static inline uintptr_t fy_thread_sum(const uint8_t *p, uintptr_t n) {
    if (n < 65536) return fy_sum(p,n);
    fy_sum_job job = {p,n/2,0};
    pthread_t worker;
    if (pthread_create(&worker,NULL,fy_sum_worker,&job)) return fy_sum(p,n);
    uintptr_t tail = fy_sum(p+job.n,n-job.n);
    if (pthread_join(worker,NULL)) abort();
    return job.sum + tail;
}
`
