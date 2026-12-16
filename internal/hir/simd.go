package hir

import "github.com/0disoft/fairyc/internal/hardware"

var vectorShapes = func() map[Type]hardware.Shape {
	m := map[Type]hardware.Shape{}
	hardware.EachFixed(func(s hardware.Shape) { m[builtin(s.Name())] = s })
	return m
}()

func SIMDShape(vector Type) (Type, int) {
	s, ok := vectorShapes[vector]
	if !ok {
		return TypeInvalid, 0
	}
	return builtinTypesByName[s.Element], s.Lanes
}
func SIMDMaskBits(t Type) int  { return vectorShapes[t].MaskBits() }
func SIMDAlignment(t Type) int { return vectorShapes[t].Alignment() }
func SIMDBytes(t Type) int     { return vectorShapes[t].Bits() / 8 }
func IsSIMD(t Type) bool       { _, ok := vectorShapes[t]; return ok }
func SIMDType(name string, v2 bool) (Type, bool) {
	t, ok := builtinTypesByName[name]
	if s, valid := vectorShapes[t]; ok && valid && (v2 || s.Legacy()) {
		return t, true
	}
	return TypeInvalid, false
}

// DefaultSIMD applies the original untyped integer splat rule.
func DefaultSIMD(lane Type) Type {
	for t, s := range vectorShapes {
		if s.Legacy() && builtinTypesByName[s.Element] == lane {
			return t
		}
	}
	return TypeInvalid
}

// SIMD signatures describe the canonical MIR opcode after overload resolution.
func simdSignature(name string, v Type) ([]Type, Type, bool) {
	lane, _ := SIMDShape(v)
	if IsFloatScalar(lane) {
		switch name {
		case "simd::and", "simd::or", "simd::xor":
			return nil, TypeInvalid, false
		}
	}
	switch name {
	case "simd::read":
		if lane == TypeU8 || lane == TypeI32 || lane == TypeU32 || IsFloatScalar(lane) {
			return []Type{SharedBorrow(Slice(lane)), TypeUSize}, v, true
		}
	case "simd::write":
		if lane == TypeU8 || lane == TypeI32 || lane == TypeU32 || IsFloatScalar(lane) {
			return []Type{MutableBorrow(Slice(lane)), TypeUSize, v}, TypeVoid, true
		}
	case "simd::dot_u8":
		if lane == TypeU8 && SIMDBytes(v) == 16 {
			return []Type{v, v}, TypeU32, true
		}
	case "simd::tail_mask":
		if SIMDBytes(v) == 64 {
			return []Type{TypeUSize}, TypeUSize, true
		}
	case "simd::masked_load":
		if SIMDBytes(v) == 64 {
			return []Type{RawPointer(lane, false), TypeUSize}, v, false
		}
	case "simd::masked_store":
		if SIMDBytes(v) == 64 {
			return []Type{RawPointer(lane, true), v, TypeUSize}, TypeVoid, false
		}
	case "simd::mask_select":
		if SIMDBytes(v) == 64 {
			return []Type{v, v, TypeUSize}, v, true
		}
	case "simd::compress", "simd::expand":
		if SIMDBytes(v) == 64 && lane != TypeU8 {
			return []Type{v, TypeUSize}, v, true
		}
	case "simd::gather":
		if SIMDBytes(v) == 32 && SIMDMaskBits(v) == 32 {
			idx, _ := SIMDType("i32x8", true)
			return []Type{RawPointer(lane, false), idx, TypeUSize}, v, false
		}
	case "simd::fma":
		if IsFloatScalar(lane) && SIMDBytes(v) == 32 {
			return []Type{v, v, v}, v, true
		}
	case "simd::mask_bits":
		return []Type{v}, TypeUSize, true
	case "simd::add_sat", "simd::sub_sat":
		if !IsFloatScalar(lane) {
			return []Type{v, v}, v, true
		}
	case "simd::shuffle":
		if IsFloatScalar(lane) {
			if lane == TypeF32 && SIMDBytes(v) == 32 {
				idx, _ := SIMDType("i32x8", true)
				return []Type{v, idx}, v, true
			}
			break
		}
		return []Type{v, v}, v, true
	case "simd::reduce_add":
		return []Type{v}, lane, true
	case "simd::load", "simd::load_unaligned":
		return []Type{RawPointer(lane, false)}, v, false
	case "simd::store", "simd::store_unaligned":
		return []Type{RawPointer(lane, true), v}, TypeVoid, false
	case "simd::splat":
		return []Type{lane}, v, true
	case "simd::extract":
		return []Type{v, TypeUSize}, lane, true
	case "simd::mul", "simd::add", "simd::sub", "simd::and", "simd::or", "simd::xor", "simd::equal", "simd::greater", "simd::min", "simd::max":
		return []Type{v, v}, v, true
	case "simd::select":
		return []Type{v, v, v}, v, true
	}
	return nil, TypeInvalid, false
}
