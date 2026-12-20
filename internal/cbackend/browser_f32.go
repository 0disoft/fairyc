package cbackend

import "github.com/0disoft/fairyc/internal/hir"

// Keep floating values out of the JavaScript number conversion path.
const browserF32Helpers = `
#include <string.h>
static inline float fy_f32_from_bits(uint32_t word) {
    float value;
    memcpy(&value, &word, sizeof value);
    return value;
}
static inline uint32_t fy_f32_to_bits(float value) {
    uint32_t word;
    memcpy(&word, &value, sizeof word);
    return word;
}
`

func browserF32Storage(plan *emissionAnalysis, typ hir.Type) bool {
	if typ == hir.TypeF32 {
		return true
	}
	if elem, ok := hir.IndexedViewElement(typ); ok {
		return elem == hir.TypeF32
	}
	if elem, n, ok := hir.FixedArrayParts(typ); ok {
		return elem == hir.TypeF32 && hir.ExecutableFixedArrayShape(elem, n)
	}
	i, ok := plan.structByType[typ]
	if !ok {
		return false
	}
	fields := plan.structTypes[i].definition.Fields
	for _, field := range fields {
		if field.Type != hir.TypeF32 {
			return false
		}
	}
	return len(fields) > 0
}
