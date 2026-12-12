package hir

// Assembly accepts one canonical instruction. Operand order is source first,
// then the old destination for read-modify-write instructions.
func ValidAssembly(target, op, memory string, clobbers []string, result Type, inputs []Type) bool {
	if target != "x86_64" || len(clobbers) > 10 {
		return false
	}
	cc := false
	for i, name := range clobbers {
		switch name {
		case "cc":
			cc = true
		case "rax", "rcx", "rdx", "rsi", "rdi", "r8", "r9", "r10", "r11":
		default:
			return false
		}
		for _, prev := range clobbers[:i] {
			if name == prev {
				return false
			}
		}
	}
	scalar := func(t Type) bool { return t == TypeI32 || t == TypeU32 || t == TypeI64 || t == TypeUSize }
	if op == "load" || op == "store" {
		if len(inputs) == 0 {
			return false
		}
		elem, mut, raw := RawPointerElement(inputs[len(inputs)-1])
		if !raw || !CheckedArithmeticType(elem) {
			return false
		}
		if op == "load" {
			return memory == "read" && len(inputs) == 1 && result == elem
		}
		return memory == "write" && mut && len(inputs) == 2 && result == TypeVoid && inputs[0] == elem
	}
	if memory != "none" && memory != "barrier" {
		return false
	}
	switch op {
	case "pause", "nop":
		return result == TypeVoid && len(inputs) == 0
	case "lfence", "sfence", "mfence":
		return memory == "barrier" && result == TypeVoid && len(inputs) == 0
	case "bswap", "mov", "not", "neg":
		return scalar(result) && len(inputs) == 1 && inputs[0] == result && (op != "neg" || cc)
	case "add", "sub", "imul", "and", "or", "xor":
		return cc && scalar(result) && len(inputs) == 2 && inputs[0] == result && inputs[1] == result
	}
	return false
}
