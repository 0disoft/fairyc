package hir

type AssemblyForm uint8

const (
	AssemblyInvalid AssemblyForm = iota
	AssemblyNoOperands
	AssemblyFence
	AssemblyMove
	AssemblyLoad
	AssemblyStore
	AssemblyUnary
	AssemblyBinary
)

// AssemblyFormOf classifies canonical opcodes. Source mov with a memory
// operand becomes load or store before MIR verification and emission.
func AssemblyFormOf(op string) AssemblyForm {
	switch op {
	case "pause", "nop":
		return AssemblyNoOperands
	case "lfence", "sfence", "mfence":
		return AssemblyFence
	case "mov":
		return AssemblyMove
	case "load":
		return AssemblyLoad
	case "store":
		return AssemblyStore
	case "bswap", "not", "neg":
		return AssemblyUnary
	case "mul", "eor", "orr", "add", "sub", "imul", "and", "or", "xor":
		return AssemblyBinary
	}
	return AssemblyInvalid
}

// ValidAssembly accepts one canonical instruction. Operand order is source first,
// then the old destination for read-modify-write instructions.
func ValidAssembly(target, op, memory string, clobbers []string, result Type, inputs []Type) bool {
	if target == "riscv64" || target == "aarch64" {
		arm := target == "aarch64"
		for i, r := range clobbers {
			if arm && r != "x9" && r != "x10" && r != "x11" || !arm && r != "t0" && r != "t1" && r != "t2" {
				return false
			}
			for _, prev := range clobbers[:i] {
				if r == prev {
					return false
				}
			}
		}
		if memory != "none" && memory != "barrier" {
			return false
		}
		if op == "nop" {
			return result == TypeVoid && len(inputs) == 0
		}
		switch op {
		case "add", "sub", "mul", "and":
		case "xor", "or":
			if arm {
				return false
			}
		case "eor", "orr":
			if !arm {
				return false
			}
		default:
			return false
		}
		return len(inputs) == 2 && inputs[0] == result && inputs[1] == result && (result == TypeI32 || result == TypeU32 || result == TypeI64 || result == TypeUSize)
	}
	if op == "mul" || op == "eor" || op == "orr" {
		return false
	}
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
	form := AssemblyFormOf(op)
	if form == AssemblyLoad || form == AssemblyStore {
		if len(inputs) == 0 {
			return false
		}
		elem, mut, raw := RawPointerElement(inputs[len(inputs)-1])
		if !raw || !CheckedArithmeticType(elem) {
			return false
		}
		if form == AssemblyLoad {
			return memory == "read" && len(inputs) == 1 && result == elem
		}
		return memory == "write" && mut && len(inputs) == 2 && result == TypeVoid && inputs[0] == elem
	}
	if memory != "none" && memory != "barrier" {
		return false
	}
	switch form {
	case AssemblyNoOperands:
		return result == TypeVoid && len(inputs) == 0
	case AssemblyFence:
		return memory == "barrier" && result == TypeVoid && len(inputs) == 0
	case AssemblyMove, AssemblyUnary:
		return scalar(result) && len(inputs) == 1 && inputs[0] == result && (op != "neg" || cc)
	case AssemblyBinary:
		return cc && scalar(result) && len(inputs) == 2 && inputs[0] == result && inputs[1] == result
	}
	return false
}
