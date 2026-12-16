package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/mir"
)

func emitCPUAttribute(out *strings.Builder, feature string) {
	if feature == "auto" {
		fmt.Fprintf(out, "\n#if defined(__x86_64__) && defined(__linux__) && defined(__GNUC__) && !defined(__clang__)\n__attribute__((target_clones(%s,\"default\")))\n#endif\n", quotedVariants())
		return
	}
	f, ok := hardware.Lookup(feature)
	if !ok || !hardware.Specializable(feature) {
		return
	}
	switch f.Arch {
	case "x86_64":
		if feature == "fma" {
			f.Name = "avx2,fma"
		}
		fmt.Fprintf(out, "\n#if defined(__x86_64__)\n__attribute__((target(\"%s\"),noinline))\n#endif\n", f.Name)
	case "aarch64":
		attr := "+simd"
		if feature == "dotprod" {
			attr = "+dotprod"
		}
		fmt.Fprintf(out, "\n#if defined(__aarch64__)\n__attribute__((target(%q),noinline))\n#endif\n", attr)
	case "riscv64":
		out.WriteString("\n#if defined(__riscv) && __GNUC__ >= 15\n__attribute__((target(\"arch=+v\"),noinline))\n#endif\n")
	}
}

func emitHardware(out *strings.Builder, op mir.Operation, args [3]string) error {
	dst := fmt.Sprintf("fy_l_%d", op.DestinationLocal)
	a, b, c := args[0], args[1], args[2]
	if f, ok := hardware.Query(op.Operator); ok {
		fmt.Fprintf(out, "    %s = FY_HAS_%s;\n", dst, strings.ToUpper(f.Name))
		return nil
	}
	switch op.Operator {
	case "simd::lanes_u8":
		fmt.Fprintf(out, "    %s = fy_lanes_u8();\n", dst)
	case "simd::add_sat_even_u8":
		fmt.Fprintf(out, "    fy_add_sat_even_u8(%s,%s,%s);\n", a, b, c)
	case "simd::add_sat_bytes":
		fmt.Fprintf(out, "    fy_add_sat_u8((%s).data,(%s).length,%s);\n", a, a, b)
	case "simd::add_sat_u8":
		fmt.Fprintf(out, "    fy_add_sat_u8(%s,%s,%s);\n", a, b, c)
	case "simd::scale_f32":
		fmt.Fprintf(out, "    fy_scale_f32(%s,%s,%s);\n", a, b, c)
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
		if strings.HasPrefix(name, "atomic_local::") {
			a = "(&" + a + ")"
			name = strings.Replace(name, "atomic_local::", "atomic::", 1)
		}
		order, failure, _ := strings.Cut(orders, ".")
		mo := "__ATOMIC_" + strings.ToUpper(order)
		if name != "atomic::fence" && !strings.HasPrefix(op.Operator, "atomic_local::") {
			fmt.Fprintf(out, "    if (!(%s) || ((uintptr_t)(%s) & (sizeof(*%s)-1u))) abort();\n", a, a, a)
		}
		switch name {
		case "atomic::load":
			fmt.Fprintf(out, "    %s = __atomic_load_n(%s, %s);\n", dst, a, mo)
		case "atomic::store":
			fmt.Fprintf(out, "    __atomic_store_n(%s, %s, %s);\n", a, b, mo)
		case "atomic::fence":
			fmt.Fprintf(out, "    __atomic_thread_fence(%s);\n", mo)
		case "atomic::compare_exchange":
			fmt.Fprintf(out, "    { __typeof__(*%s) expected = %s; %s = __atomic_compare_exchange_n(%s, &expected, %s, 0, %s, __ATOMIC_%s); }\n", a, b, dst, a, c, mo, strings.ToUpper(failure))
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

var cpuSupport = func() string {
	var out strings.Builder
	out.WriteString(`
#if defined(__linux__) && (defined(__aarch64__) || defined(__riscv))
#include <sys/auxv.h>
#endif
#if defined(__linux__) && defined(__aarch64__)
#include <asm/hwcap.h>
#endif
`)
	for _, f := range hardware.Features() {
		guard, expr := "0", "0"
		switch f.Name {
		case "sse2":
			guard, expr = "defined(__x86_64__)", "1"
		case "neon":
			guard, expr = "defined(__aarch64__)", "1"
		case "dotprod":
			guard, expr = "defined(__aarch64__) && defined(HWCAP_ASIMDDP)", "(getauxval(AT_HWCAP) & HWCAP_ASIMDDP) != 0"
		case "sve":
			guard, expr = "defined(__aarch64__) && defined(HWCAP_SVE)", "(getauxval(AT_HWCAP) & HWCAP_SVE) != 0"
		case "sve2":
			guard, expr = "defined(__aarch64__) && defined(HWCAP2_SVE2)", "(getauxval(AT_HWCAP2) & HWCAP2_SVE2) != 0"
		case "rvv":
			guard, expr = "defined(__linux__) && defined(__riscv) && __GNUC__ >= 15", "(getauxval(AT_HWCAP) & (1UL << ('V'-'A'))) != 0"
		default:
			if f.Arch == "x86_64" {
				guard = "defined(__x86_64__)"
				expr = fmt.Sprintf("!!__builtin_cpu_supports(%q)", f.Name)
			}
		}
		if f.Requires != "" {
			expr = "FY_HAS_" + strings.ToUpper(f.Requires) + " && (" + expr + ")"
		}
		name := "FY_HAS_" + strings.ToUpper(f.Name)
		fmt.Fprintf(&out, "#if %s\n#define %s (%s)\n#else\n#define %s 0\n#endif\n", guard, name, expr, name)
	}
	return out.String()
}()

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

// NativeHardwareSupport supplies the same dispatch and baseline fallback to
// standalone LLVM links as to C emission.
func NativeHardwareSupport(scale bool) string {
	source := cpuSupport
	for _, f := range hardware.Features() {
		if f.Arch == "aarch64" || f.Name == "rvv" {
			source += fmt.Sprintf("int fy_cpu_has_%s(void) { static int cached; int x=__atomic_load_n(&cached,__ATOMIC_RELAXED); if (!x) { x=FY_HAS_%s ? 2 : 1; __atomic_store_n(&cached,x,__ATOMIC_RELAXED); } return x==2; }\n", f.Name, strings.ToUpper(f.Name))
			continue
		}
		source += fmt.Sprintf("int fy_cpu_has_%s(void) { return FY_HAS_%s; }\n", f.Name, strings.ToUpper(f.Name))
	}
	if scale {
		source += "#include <stdint.h>\n#include <stdlib.h>\n" + scaleSupport + scalableSupport + strings.ReplaceAll(scalableFunctions, "FY_KERNEL", "") + scaleFunction
	}
	return source
}

const scaleSupport = `
#if defined(__riscv) && __GNUC__ >= 15
#include <riscv_vector.h>
__attribute__((target("arch=+v"),noinline))
static void fy_rvv_scale(float *p, uintptr_t n, float k) {
    while (n) {
        size_t vl = __riscv_vsetvl_e32m1(n);
        vfloat32m1_t x = __riscv_vle32_v_f32m1(p, vl);
        __riscv_vse32_v_f32m1(p, __riscv_vfmul_vf_f32m1(x, k, vl), vl);
        p += vl;
        n -= vl;
    }
}
#elif defined(__x86_64__)
#include <immintrin.h>
__attribute__((target("avx2"),noinline))
static void fy_avx_scale(float *p, uintptr_t n, float k) {
    while (n >= 8) {
        _mm256_storeu_ps(p, _mm256_mul_ps(_mm256_loadu_ps(p), _mm256_set1_ps(k)));
        p += 8;
        n -= 8;
    }
    while (n--) *p++ *= k;
}
#elif defined(__aarch64__)
#include <arm_neon.h>
#endif
`

// LLVM links one external helper. Partitioned C output needs private copies.
const scaleFunction = `void fy_scale_f32(float *p, uintptr_t n, float k) {
    if (!n) return;
    if (!p || ((uintptr_t)p & 3u) || n > UINTPTR_MAX/sizeof(float)) abort();
#if defined(__riscv) && __GNUC__ >= 15
    if (FY_HAS_RVV) { fy_rvv_scale(p,n,k); return; }
#elif defined(__x86_64__)
    if (FY_HAS_AVX2) { fy_avx_scale(p,n,k); return; }
#elif defined(__aarch64__)
#if defined(FY_SVE_KERNELS)
    if (FY_HAS_SVE) { fy_sve_scale(p,n,k); return; }
#endif
    while (n >= 4) {
        vst1q_f32(p, vmulq_n_f32(vld1q_f32(p), k));
        p += 4;
        n -= 4;
    }
#endif
    while (n--) *p++ *= k;
}
`

func quotedVariants() string {
	names := hardware.X86Variants()
	for i, name := range names {
		names[i] = fmt.Sprintf("%q", name)
	}
	return strings.Join(names, ",")
}
