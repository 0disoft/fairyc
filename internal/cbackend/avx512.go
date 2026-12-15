package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func emitMaskedVector(out *strings.Builder, op mir.Operation, args [3]string, dst, cpu string) bool {
	lane, n := hir.SIMDShape(op.OwnerType)
	x, y := args[0], args[1]
	switch op.Operator {
	case "simd::tail_mask":
		fmt.Fprintf(out, "uintptr_t count=%s; %s=count>=%d ? UINT64_MAX >> %d : (UINT64_C(1)<<count)-1;\n", x, dst, n, 64-n)
		return true
	case "simd::masked_load", "simd::masked_store":
		fmt.Fprintf(out, "if(!%s) abort();\n", x)
	case "simd::mask_select", "simd::compress", "simd::expand":
	default:
		return false
	}
	fmt.Fprintf(out, "uint64_t mask=%s;\n", args[len(op.Operands)-1])
	if strings.HasPrefix(cpu, "avx512") && (lane != hir.TypeU8 || cpu == "avx512bw") {
		out.WriteString("#if defined(__x86_64__)\n")
		emitAVX512(out, op.Operator, x, y, dst, n)
		out.WriteString("#else\n")
		defer out.WriteString("#endif\n")
	}
	width := 64 / n
	if op.Operator == "simd::compress" || op.Operator == "simd::expand" {
		fmt.Fprintf(out, "unsigned packed=0; memset(&%s,0,64);\n", dst)
	}
	fmt.Fprintf(out, "for(unsigned i=0;i<%d;i++){ unsigned offset=i*%d; int active=(int)((mask>>i)&1);\n", n, width)
	switch op.Operator {
	case "simd::masked_load":
		fmt.Fprintf(out, "if(active) memcpy(%s.bytes+offset,(const uint8_t*)%s+offset,%d); else memset(%s.bytes+offset,0,%d);\n", dst, x, width, dst, width)
	case "simd::masked_store":
		fmt.Fprintf(out, "if(active) memcpy((uint8_t*)%s+offset,%s.bytes+offset,%d);\n", x, y, width)
	case "simd::mask_select":
		fmt.Fprintf(out, "memcpy(%s.bytes+offset,(active?%s.bytes:%s.bytes)+offset,%d);\n", dst, x, y, width)
	case "simd::compress":
		fmt.Fprintf(out, "if(active) memcpy(%s.bytes+packed++*%d,%s.bytes+offset,%d);\n", dst, width, x, width)
	case "simd::expand":
		fmt.Fprintf(out, "if(active) memcpy(%s.bytes+offset,%s.bytes+packed++*%d,%d);\n", dst, x, width, width)
	}
	out.WriteString("}\n")
	return true
}

// Move floating lanes as integer bits to preserve NaN payloads and signed zero.
func emitAVX512(out *strings.Builder, op, x, y, dst string, n int) {
	bits := 512 / n
	fmt.Fprintf(out, "__mmask%d k=(__mmask%d)mask;\n", n, n)
	switch op {
	case "simd::masked_load":
		fmt.Fprintf(out, "__m512i r=_mm512_maskz_loadu_epi%d(k,%s);\n", bits, x)
	case "simd::masked_store":
		fmt.Fprintf(out, "__m512i a; memcpy(&a,&%s,64); _mm512_mask_storeu_epi%d(%s,k,a);\n", y, bits, x)
		return
	case "simd::mask_select":
		fmt.Fprintf(out, "__m512i a,b; memcpy(&a,&%s,64); memcpy(&b,&%s,64); __m512i r=_mm512_mask_blend_epi%d(k,b,a);\n", x, y, bits)
	case "simd::compress", "simd::expand":
		fmt.Fprintf(out, "__m512i a; memcpy(&a,&%s,64); __m512i r=_mm512_maskz_%s_epi%d(k,a);\n", x, op[6:], bits)
	}
	fmt.Fprintf(out, "memcpy(&%s,&r,64);\n", dst)
}
