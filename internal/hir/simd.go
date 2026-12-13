package hir

var (
	TypeU8x32 = builtin("u8x32")
	TypeI32x8 = builtin("i32x8")
	TypeU32x8 = builtin("u32x8")
	TypeU8x16 = builtin("u8x16")
	TypeI32x4 = builtin("i32x4")
	TypeU32x4 = builtin("u32x4")
)

func SIMDShape(vector Type) (Type, int) {
	switch vector {
	case TypeU8x32:
		return TypeU8, 32
	case TypeI32x8:
		return TypeI32, 8
	case TypeU32x8:
		return TypeU32, 8
	case TypeU8x16:
		return TypeU8, 16
	case TypeI32x4:
		return TypeI32, 4
	case TypeU32x4:
		return TypeU32, 4
	}
	return TypeInvalid, 0
}

func SIMDBytes(t Type) int {
	lane, n := SIMDShape(t)
	if lane == TypeU8 {
		return n
	}
	return 4 * n
}

func IsSIMD(t Type) bool { _, n := SIMDShape(t); return n != 0 }

// SIMD signatures describe the canonical MIR opcode after overload resolution.
func simdSignature(name string, v Type) ([]Type, Type, bool) {
	lane, _ := SIMDShape(v)
	switch name {
	case "simd::load", "simd::load_unaligned":
		return []Type{RawPointer(lane, false)}, v, false
	case "simd::store", "simd::store_unaligned":
		return []Type{RawPointer(lane, true), v}, TypeVoid, false
	case "simd::splat":
		return []Type{lane}, v, true
	case "simd::extract":
		return []Type{v, TypeUSize}, lane, true
	case "simd::mul", "simd::add", "simd::sub", "simd::and", "simd::or", "simd::xor", "simd::equal", "simd::greater", "simd::shuffle":
		return []Type{v, v}, v, true
	case "simd::select":
		return []Type{v, v, v}, v, true
	}
	return nil, TypeInvalid, false
}
