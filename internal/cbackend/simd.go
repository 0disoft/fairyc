package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// The same fixed-width C representation crosses internal function boundaries on
// every backend. Only local temporaries depend on the target instruction set.
var simdPreamble = func() string {
	var out strings.Builder
	out.WriteString(`
#if defined(__SSE2__) || defined(_M_X64)
#include <emmintrin.h>
#define FY_SIMD_SSE2 1
#else
#define FY_SIMD_SSE2 0
#endif
#if defined(__AVX2__)
#include <immintrin.h>
#endif
`)
	for _, bits := range hardware.Widths() {
		fmt.Fprintf(&out, "typedef struct { uint8_t bytes[%d]; } fy_simd%d;\n", bits/8, bits)
	}
	return out.String()
}()

func emitSIMD(out *strings.Builder, op mir.Operation, args [3]string) error {
	width := hir.SIMDBytes(op.OwnerType)
	lane, count := hir.SIMDShape(op.OwnerType)
	dst := fmt.Sprintf("fy_l_%d", op.DestinationLocal)
	a, b := args[0], args[1]
	switch op.Operator {
	case "simd::load", "simd::load_unaligned", "simd::store", "simd::store_unaligned":
		if strings.HasSuffix(op.Operator, "_unaligned") {
			fmt.Fprintf(out, "    if (!%s) abort();\n", a)
		} else {
			fmt.Fprintf(out, "    if (!%s || ((uintptr_t)%s & %du)) abort();\n", a, a, hir.SIMDAlignment(op.OwnerType)-1)
		}
		if op.Type == hir.TypeVoid {
			fmt.Fprintf(out, "    memcpy(%s, &%s, %d);\n", a, b, width)
		} else {
			fmt.Fprintf(out, "    memcpy(&%s, %s, %d);\n", dst, a, width)
		}
		return nil
	}
	scalar := "uint32_t"
	if lane == hir.TypeU8 {
		scalar = "uint8_t"
	}
	if lane == hir.TypeF32 {
		scalar = "float"
	} else if lane == hir.TypeF64 {
		scalar = "double"
	}
	out.WriteString("    {\n")
	defer out.WriteString("    }\n")
	if op.Operator == "simd::extract" {
		fmt.Fprintf(out, "        uintptr_t index = %s;\n        %s = 0;\n        if (index < %d) memcpy(&%s, %s.bytes + index * sizeof(%s), sizeof(%s));\n", b, dst, count, dst, a, dst, dst)
		return nil
	}
	if op.Operator == "simd::splat" {
		fmt.Fprintf(out, "        %s value = (%s)%s;\n        for (unsigned i = 0; i < %d; ++i) memcpy(%s.bytes + i*sizeof(value), &value, sizeof(value));\n", scalar, scalar, a, count, dst)
		return nil
	}
	if op.Operator == "simd::reduce_add" {
		fmt.Fprintf(out, "        %s a[%d]; memcpy(a, &%s, %d); volatile %s sum = a[0]; for (unsigned i=1;i<%d;++i) sum = (%s)(sum+a[i]);\n", scalar, count, a, width, scalar, count, scalar)
		fmt.Fprintf(out, "        %s value=sum; memcpy(&%s,&value,sizeof(value));\n", scalar, dst)
		return nil
	}
	if hir.IsFloatScalar(lane) {
		if op.Operator == "simd::select" {
			fmt.Fprintf(out, "        for(unsigned i=0;i<%d;++i) %s.bytes[i]=(%s.bytes[i]&%s.bytes[i])|(~%s.bytes[i]&%s.bytes[i]);\n", width, dst, a, b, a, args[2])
			return nil
		}
		fmt.Fprintf(out, "        %s a[%d],b[%d]; memcpy(a,&%s,%d); memcpy(b,&%s,%d);\n", scalar, count, count, a, width, b, width)
		if op.Operator == "simd::equal" || op.Operator == "simd::greater" {
			cmp := "=="
			if op.Operator == "simd::greater" {
				cmp = ">"
			}
			fmt.Fprintf(out, "        for(unsigned i=0;i<%d;++i) memset(%s.bytes+i*sizeof(*a),a[i]%sb[i]?255:0,sizeof(*a));\n", count, dst, cmp)
			return nil
		}
		opText := map[string]string{"simd::add": "+", "simd::sub": "-", "simd::mul": "*"}[op.Operator]
		if opText == "" {
			return fmt.Errorf("unsupported floating vector operation")
		}
		suffix, reg := "ps", "__m128"
		if lane == hir.TypeF64 {
			suffix, reg = "pd", "__m128d"
		}
		// Materialize the result at the declared precision before another
		// operation can consume it, even under host FMA contraction.
		emit := func(prefix, typ string, bytes int) {
			fmt.Fprintf(out, "        for(unsigned i=0;i<%d;i+=%d){ volatile %s v=%s_%s_%s(%s_loadu_%s(a+i),%s_loadu_%s(b+i)); %s_storeu_%s(a+i,v); }\n", count, bytes*count/width, typ, prefix, op.Operator[6:], suffix, prefix, suffix, prefix, suffix, prefix, suffix)
		}
		if width >= 32 {
			out.WriteString("#if defined(__AVX2__)\n")
			emit("_mm256", strings.Replace(reg, "128", "256", 1), 32)
			out.WriteString("#elif FY_SIMD_SSE2\n")
		} else {
			out.WriteString("#if FY_SIMD_SSE2\n")
		}
		emit("_mm", reg, 16)
		fmt.Fprintf(out, "#else\n        for(unsigned i=0;i<%d;++i){ volatile %s value=a[i]%sb[i]; a[i]=value; }\n#endif\n        memcpy(&%s,a,%d);\n", count, scalar, opText, dst, width)
		return nil
	}
	suffix := "32"
	sign := "_mm_set1_epi32(INT32_MIN)"
	if count == 16 {
		suffix = "8"
		sign = "_mm_set1_epi8(INT8_MIN)"
	}
	var native, scalarExpr string
	guard := "FY_SIMD_SSE2"
	switch op.Operator {
	case "simd::mul":
		scalarExpr = "a[i]*b[i]"
	case "simd::add":
		native = "_mm_add_epi" + suffix + "(a,b)"
		scalarExpr = "a[i]+b[i]"
	case "simd::sub":
		native = "_mm_sub_epi" + suffix + "(a,b)"
		scalarExpr = "a[i]-b[i]"
	case "simd::and":
		native = "_mm_and_si128(a,b)"
		scalarExpr = "a[i]&b[i]"
	case "simd::or":
		native = "_mm_or_si128(a,b)"
		scalarExpr = "a[i]|b[i]"
	case "simd::xor":
		native = "_mm_xor_si128(a,b)"
		scalarExpr = "a[i]^b[i]"
	case "simd::equal":
		native = "_mm_cmpeq_epi" + suffix + "(a,b)"
		scalarExpr = "a[i]==b[i] ? -1 : 0"
	case "simd::greater":
		if lane == hir.TypeI32 {
			native = "_mm_cmpgt_epi32(a,b)"
			scalarExpr = "(a[i]^UINT32_C(0x80000000)) > (b[i]^UINT32_C(0x80000000)) ? -1 : 0"
		} else {
			native = fmt.Sprintf("_mm_cmpgt_epi%s(_mm_xor_si128(a,%s),_mm_xor_si128(b,%s))", suffix, sign, sign)
			scalarExpr = "a[i]>b[i] ? -1 : 0"
		}
	case "simd::select":
		native = "_mm_or_si128(_mm_and_si128(a,b),_mm_andnot_si128(a,c))"
		scalarExpr = "(a[i]&b[i])|(~a[i]&c[i])"
	case "simd::shuffle":
		scalarExpr = fmt.Sprintf("b[i]<%d ? a[b[i]] : 0", count)
		if count == 16 {
			guard = "defined(__AVX2__)"
			native = "_mm_shuffle_epi8(a,_mm_or_si128(b,_mm_cmpeq_epi8(_mm_min_epu8(b,_mm_set1_epi8(16)),_mm_set1_epi8(16))))"
		}
	default:
		return fmt.Errorf("unsupported SIMD operation %s", op.Operator)
	}
	// Let the target-specific compiler vectorize the full lane loop.
	if width >= 32 {
		native = ""
	}
	if native != "" {
		fmt.Fprintf(out, "#if %s\n", guard)
		for i := range op.Operands {
			fmt.Fprintf(out, "        __m128i %c; memcpy(&%c, &%s, 16);\n", 'a'+i, 'a'+i, args[i])
		}
		fmt.Fprintf(out, "        __m128i r = %s; memcpy(&%s, &r, 16);\n#else\n", native, dst)
	}
	for i := range op.Operands {
		fmt.Fprintf(out, "        %s %c[%d]; memcpy(%c, &%s, %d);\n", scalar, 'a'+i, count, 'a'+i, args[i], width)
	}
	fmt.Fprintf(out, "        %s r[%d];\n        for (unsigned i=0; i<%d; ++i) r[i] = (%s)(%s);\n        memcpy(&%s, r, %d);\n", scalar, count, count, scalar, scalarExpr, dst, width)
	if native != "" {
		out.WriteString("#endif\n")
	}
	return nil
}
