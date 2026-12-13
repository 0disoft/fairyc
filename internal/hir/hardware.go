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
	return strings.HasPrefix(name, "atomic::") || strings.HasPrefix(name, "cpu::") || name == "simd::sum" || name == "thread::sum"
}
