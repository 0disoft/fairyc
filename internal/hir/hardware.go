package hir

import "strings"

// Atomic memory orders are part of the opcode, never runtime integers.
// Both source checking and MIR verification use this admission table.
func AtomicSignature(name string) ([]Type, Type, bool) {
	op, orders, found := strings.Cut(name, ".")
	if !found {
		return nil, TypeInvalid, false
	}
	order, failure, cas := strings.Cut(orders, ".")
	if cas != (op == "atomic::compare_exchange") {
		return nil, TypeInvalid, false
	}
	switch order {
	case "relaxed", "acquire", "release", "acq_rel", "seq_cst":
	default:
		return nil, TypeInvalid, false
	}
	p := RawPointer(TypeU32, true)
	switch op {
	case "atomic::load":
		if order != "release" && order != "acq_rel" {
			return []Type{p}, TypeU32, false
		}
	case "atomic::store":
		if order != "acquire" && order != "acq_rel" {
			return []Type{p, TypeU32}, TypeVoid, false
		}
	case "atomic::exchange", "atomic::fetch_add", "atomic::fetch_sub", "atomic::fetch_and", "atomic::fetch_or", "atomic::fetch_xor":
		return []Type{p, TypeU32}, TypeU32, false
	case "atomic::compare_exchange":
		if failure == "relaxed" || failure == "acquire" && (order == "acquire" || order == "acq_rel" || order == "seq_cst") || failure == "seq_cst" && order == "seq_cst" {
			return []Type{p, TypeU32, TypeU32}, TypeBool, false
		}
	case "atomic::fence":
		if order != "relaxed" {
			return []Type{}, TypeVoid, false
		}
	}
	return nil, TypeInvalid, false
}

func HardwareOp(name string) bool {
	return strings.HasPrefix(name, "atomic_local::") || strings.HasPrefix(name, "atomic::") || strings.HasPrefix(name, "cpu::") || name == "simd::add_sat_even_u8" || name == "simd::add_sat_u8" || name == "simd::add_sat_bytes" || name == "simd::lanes_u8" || name == "simd::scale_f32" || name == "simd::sum" || name == "thread::sum"
}

func AtomicInteger(t Type) bool { return t == TypeU32 || t == TypeU64 || t == TypeUSize }
func AtomicPointer(t Type) bool { _, _, ok := RawPointerElement(t); return ok }

// Keep the same legal order pairs for every supported word width.
func TypedAtomicSignature(name string, elem Type) ([]Type, Type, bool) {
	local := strings.HasPrefix(name, "atomic_local::")
	if local {
		name = strings.Replace(name, "atomic_local::", "atomic::", 1)
	}
	args, result, _ := AtomicSignature(name)
	if len(args) == 0 || !AtomicInteger(elem) && (!AtomicPointer(elem) || local || strings.HasPrefix(name, "atomic::fetch_")) {
		return nil, TypeInvalid, false
	}
	args[0] = RawPointer(elem, true)
	if local {
		args[0] = elem
	}
	for i := 1; i < len(args); i++ {
		args[i] = elem
	}
	if result == TypeU32 {
		result = elem
	}
	return args, result, local
}

// HardwareComparison extends comparisons only on the language 22 surface.
func HardwareComparison(t Type) bool { return IsFloatScalar(t) || t == TypeU64 }
