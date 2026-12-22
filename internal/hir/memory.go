package hir

import "github.com/0disoft/fairyc/internal/hardware"

// MemorySignature uses TypeInvalid for a raw integer pointer of either permission.
func MemorySignature(name string) (params []Type, result Type, safe bool) {
	if read, ok := Endian(name); ok {
		failure := TypeU32
		if read.OffsetError() {
			failure = TypeUSize
		}
		return []Type{SharedBorrow(TypeByteSlice), TypeUSize}, Result(read.Value, failure), true
	}
	if params, result, ok := FixedIntegerSignature(name); ok {
		return params, result, true
	}
	if _, ok := hardware.Query(name); ok {
		return []Type{}, TypeBool, true
	}
	switch name {
	case "simd::add_sat_bytes":
		return []Type{MutableBorrow(TypeByteSlice), TypeU8}, TypeVoid, true
	case "simd::lanes_u8":
		return []Type{}, TypeUSize, true
	case "simd::add_sat_even_u8", "simd::add_sat_u8":
		return []Type{RawPointer(TypeU8, true), TypeUSize, TypeU8}, TypeVoid, false
	case "simd::scale_f32":
		return []Type{RawPointer(TypeF32, true), TypeUSize, TypeF32}, TypeVoid, false
	case "cpu::cache_line":
		return []Type{}, TypeUSize, true
	case "cpu::aligned":
		return []Type{SharedBorrow(TypeByteSlice), TypeUSize}, TypeBool, true
	case "cpu::prefetch":
		return []Type{SharedBorrow(TypeByteSlice), TypeUSize}, TypeVoid, true
	case "simd::sum", "thread::sum":
		return []Type{SharedBorrow(TypeByteSlice)}, TypeUSize, true
	case "bits::trailing_zeros", "bits::leading_zeros", "bits::count_ones":
		return []Type{TypeUSize}, TypeUSize, true
	case "mem::copy":
		return []Type{MutableBorrow(TypeByteSlice), SharedBorrow(TypeByteSlice)}, TypeUSize, true
	case "mem::fill":
		return []Type{MutableBorrow(TypeByteSlice), TypeU8}, TypeVoid, true
	case "compiler_barrier":
		return []Type{}, TypeVoid, false
	case "mem_zero":
		return []Type{TypeInvalid, TypeUSize}, TypeVoid, false
	case "mem_set":
		return []Type{TypeInvalid, TypeU8, TypeUSize}, TypeVoid, false
	case "mem_copy", "mem_move":
		return []Type{TypeInvalid, TypeInvalid, TypeUSize}, TypeVoid, false
	case "mem_compare":
		return []Type{TypeInvalid, TypeInvalid, TypeUSize}, TypeI32, false
	}
	return AtomicSignature(name)
}

func MemoryArgument(name string, index int, expected, actual Type) bool {
	if name == "thread::sum" {
		return actual == SharedBorrow(TypeByteSlice)
	}
	if index == 0 {
		switch name {
		case "simd::masked_load", "simd::masked_store", "simd::gather", "simd::load", "simd::load_unaligned", "simd::store", "simd::store_unaligned":
			elem, mut, raw := RawPointerElement(actual)
			want, write, _ := RawPointerElement(expected)
			unaligned := name == "simd::load_unaligned" || name == "simd::store_unaligned"
			return raw && (!write || mut) && (elem == want || unaligned && elem == TypeU8)
		}
	}
	if name == "volatile_read" && index == 0 {
		elem, _, raw := RawPointerElement(actual)
		return raw && RawPointer(elem, false) == expected
	}
	if name == "simd::read" && index == 0 {
		e, ok := IndexedViewElement(expected)
		return ok && (actual == expected || actual == MutableBorrow(Slice(e)))
	}
	if expected != TypeInvalid {
		return actual == expected || expected == SharedBorrow(TypeByteSlice) && actual == MutableBorrow(TypeByteSlice)
	}
	elem, mutable, raw := RawPointerElement(actual)
	if name == "read_unaligned" || name == "write_unaligned" {
		return raw && elem == TypeU8 && (name == "read_unaligned" || mutable)
	}
	return raw && CheckedArithmeticType(elem) && (index != 0 || name == "mem_compare" || mutable)
}

func TypedMemoryBuiltin(name string) bool {
	return name == "volatile_read" || name == "volatile_write" || name == "read_unaligned" || name == "write_unaligned" || name == "byte_swap"
}

// TypedMemorySignature keeps the selected scalar separate from the byte pointer.
func TypedMemorySignature(name string, scalar Type) ([]Type, Type, bool) {
	if scalar == (Type{}) {
		return MemorySignature(name)
	}
	if HardwareOp(name) {
		return TypedAtomicSignature(name, scalar)
	}
	if IsSIMD(scalar) {
		return simdSignature(name, scalar)
	}
	if CheckedArithmeticType(scalar) {
		switch name {
		case "volatile_read":
			return []Type{RawPointer(scalar, false)}, scalar, false
		case "volatile_write":
			return []Type{RawPointer(scalar, true), scalar}, TypeVoid, false
		case "read_unaligned":
			return []Type{TypeInvalid}, scalar, false
		case "write_unaligned":
			return []Type{TypeInvalid, scalar}, TypeVoid, false
		case "byte_swap":
			return []Type{scalar}, scalar, true
		}
	}
	return nil, TypeInvalid, false
}
