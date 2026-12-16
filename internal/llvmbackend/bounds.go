package llvmbackend

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// A success edge proves the index range for an unchanged usize. Walk
// single-predecessor chains only, with a fixed budget even for cyclic CFGs.
func (b *builder) provenIndex(index mir.Operand, n uint64) bool {
	if index.Kind == mir.OperandUSize {
		return index.U64 < n
	}
	if index.Kind != mir.OperandLocal || b.locals[index.Local] != hir.TypeUSize || b.proof.addresses[index.Local] != 0 {
		return false
	}
	block := b.proof.block
	for budget := 64; budget > 0; budget-- {
		for _, o := range block.Operations {
			budget--
			if budget <= 0 || o.DestinationLocal == index.Local {
				return false
			}
		}
		prev := b.proof.predecessor[block.ID]
		if prev == nil {
			return false
		}
		t := prev.Terminator
		if t.Kind == mir.TerminatorCall {
			return false
		}
		if t.Kind == mir.TerminatorSwitch && len(t.Successors) == 2 && t.Successors[0] == block.ID {
			switch t.SwitchKind {
			case "checked-array-index":
				if len(t.SwitchOperands) == 2 && t.SwitchOperands[1] == index {
					_, size, valid := hir.FixedArrayParts(b.locals[t.SwitchOperands[0].Local])
					if valid && size <= n {
						return true
					}
				}
			case "bool", "assert":
				if b.provenComparison(prev, index, n) {
					return true
				}
			}
		}
		block = prev
	}
	return false
}

// Match the canonical lowering of i < array.len or i < CONSTANT. The
// captured index and bound must refer to the values at the branch.
func (b *builder) provenComparison(block *mir.Block, index mir.Operand, n uint64) bool {
	ops := block.Operations
	test := block.Terminator.SwitchOperands
	if len(ops) == 0 || len(test) != 1 || test[0].Kind != mir.OperandLocal {
		return false
	}
	cmp := ops[len(ops)-1]
	if cmp.Kind != mir.OperationBinary || cmp.Operator != "<" || cmp.OwnerType != hir.TypeUSize || cmp.DestinationLocal != test[0].Local || len(cmp.Operands) != 2 {
		return false
	}
	left, right := cmp.Operands[0], cmp.Operands[1]
	ops = ops[:len(ops)-1]
	if right.Kind == mir.OperandLocal && n == ^uint64(0) && b.locals[right.Local] == hir.TypeUSize {
		// Any usize is at most MaxUint. The strict comparison proves room for one.
	} else if right.Kind == mir.OperandLocal {
		if len(ops) == 0 {
			return false
		}
		length := ops[len(ops)-1]
		if length.Kind != mir.OperationArrayLength || length.DestinationLocal != right.Local || len(length.Operands) != 1 || length.DestinationLocal == index.Local || length.DestinationLocal == left.Local {
			return false
		}
		_, size, ok := hir.FixedArrayParts(b.locals[length.Operands[0].Local])
		if !ok || size > n {
			return false
		}
		ops = ops[:len(ops)-1]
	} else if right.Kind != mir.OperandUSize || right.U64 > n {
		return false
	}
	if left == index {
		return true
	}
	if left.Kind != mir.OperandLocal || len(ops) == 0 {
		return false
	}
	capture := ops[len(ops)-1]
	return capture.Kind == mir.OperationAssign && capture.DestinationLocal == left.Local && len(capture.Operands) == 1 && capture.Operands[0] == index
}

// A checked usize increment is redundant when the current value was below
// another usize. Follow only the final capture before the arithmetic check.
// Address-taken counters and calls remain barriers in provenIndex.
func (b *builder) provenIncrement(t mir.Terminator) bool {
	if t.SwitchType != hir.TypeUSize || t.Operator != "+" || len(t.SwitchOperands) != 2 {
		return false
	}
	index, step := t.SwitchOperands[0], t.SwitchOperands[1]
	if step.Kind != mir.OperandUSize || step.U64 == 0 || index.Kind != mir.OperandLocal || b.proof.addresses[index.Local] != 0 {
		return false
	}
	ops := b.proof.block.Operations
	if len(ops) >= 2 && ops[len(ops)-1].Kind == mir.OperationArithmeticCheck {
		capture := ops[len(ops)-2]
		if capture.Kind == mir.OperationAssign && capture.DestinationLocal == index.Local && len(capture.Operands) == 1 {
			index = capture.Operands[0]
		}
	}
	return b.provenIndex(index, ^uint64(0)-step.U64+1)
}
