package hir

// MemorySignature uses TypeInvalid for a raw integer pointer of either permission.
func MemorySignature(name string) (params []Type, result Type, safe bool) {
	switch name {
	case "mem::copy":
		return []Type{MutableBorrow(TypeByteSlice), SharedBorrow(TypeByteSlice)}, TypeUSize, true
	case "mem::fill":
		return []Type{MutableBorrow(TypeByteSlice), TypeU8}, TypeVoid, true
	case "mem_zero":
		return []Type{TypeInvalid, TypeUSize}, TypeVoid, false
	case "mem_set":
		return []Type{TypeInvalid, TypeU8, TypeUSize}, TypeVoid, false
	case "mem_copy", "mem_move":
		return []Type{TypeInvalid, TypeInvalid, TypeUSize}, TypeVoid, false
	case "mem_compare":
		return []Type{TypeInvalid, TypeInvalid, TypeUSize}, TypeI32, false
	}
	return nil, TypeInvalid, false
}

func MemoryArgument(name string, index int, expected, actual Type) bool {
	if expected != TypeInvalid {
		return actual == expected || name == "mem::copy" && index == 1 && actual == MutableBorrow(TypeByteSlice)
	}
	elem, mutable, raw := RawPointerElement(actual)
	return raw && CheckedArithmeticType(elem) && (index != 0 || name == "mem_compare" || mutable)
}
