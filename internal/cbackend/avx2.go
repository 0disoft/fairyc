package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// The caller emits the portable branch for non-x86 compilation.
func emitAVX2(out *strings.Builder, op mir.Operation, args [3]string, dst string, lane hir.Type) bool {
	var code strings.Builder
	switch op.Operator {
	case "simd::shuffle", "simd::gather":
		if lane == hir.TypeU8 {
			return false
		}
		fmt.Fprintf(&code, "__m256i idx; memcpy(&idx,&%s,32);\n", args[1])
		if op.Operator == "simd::shuffle" {
			fmt.Fprintf(&code, "__m256i a; memcpy(&a,&%s,32); __m256i r=_mm256_and_si256(_mm256_permutevar8x32_epi32(a,idx),_mm256_cmpeq_epi32(_mm256_srli_epi32(idx,3),_mm256_setzero_si256()));\n", args[0])
		} else {
			fmt.Fprintf(&code, "if(!%s) abort(); uintptr_t n=%s; __m256i mask=_mm256_and_si256(_mm256_cmpgt_epi32(idx,_mm256_set1_epi32(-1)),n>INT32_MAX?_mm256_set1_epi32(-1):_mm256_cmpgt_epi32(_mm256_set1_epi32((int)n),idx));\n", args[0], args[2])
			if lane == hir.TypeF32 {
				fmt.Fprintf(&code, "__m256 r=_mm256_mask_i32gather_ps(_mm256_setzero_ps(),(const float*)%s,idx,_mm256_castsi256_ps(mask),4);\n", args[0])
			} else {
				fmt.Fprintf(&code, "__m256i r=_mm256_mask_i32gather_epi32(_mm256_setzero_si256(),(const int*)%s,idx,mask,4);\n", args[0])
			}
		}
	case "simd::mask_bits":
		expr := "_mm256_movemask_ps(_mm256_castsi256_ps(a))"
		if lane == hir.TypeF64 {
			expr = "_mm256_movemask_pd(_mm256_castsi256_pd(a))"
		} else if lane == hir.TypeU8 {
			expr = "_mm256_movemask_epi8(a)"
		}
		fmt.Fprintf(&code, "__m256i a; memcpy(&a,&%s,32); %s=(uint32_t)%s;\n", args[0], dst, expr)
	case "simd::add_sat", "simd::sub_sat":
		if lane != hir.TypeU8 {
			return false
		}
		fmt.Fprintf(&code, "__m256i a,b; memcpy(&a,&%s,32); memcpy(&b,&%s,32); __m256i r=_mm256_%ss_epu8(a,b);\n", args[0], args[1], op.Operator[6:9])
	case "simd::fma":
		typ, suffix := "__m256", "ps"
		if lane == hir.TypeF64 {
			typ, suffix = "__m256d", "pd"
		}
		fmt.Fprintf(&code, "%s a,b,c; memcpy(&a,&%s,32); memcpy(&b,&%s,32); memcpy(&c,&%s,32); %s r=_mm256_fmadd_%s(a,b,c);\n", typ, args[0], args[1], args[2], typ, suffix)
	default:
		return false
	}
	out.WriteString("#if defined(__x86_64__)\n")
	out.WriteString(code.String())
	if op.Operator != "simd::mask_bits" {
		fmt.Fprintf(out, "memcpy(&%s,&r,32);\n", dst)
	}
	out.WriteString("#else\n")
	return true
}
