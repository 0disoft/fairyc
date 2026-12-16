package llvmbackend

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// A unique incoming true edge can establish a lower bound on an immutable
// descriptor's length. Never carry this through calls, joins or a new block.
func (p *proofPlan) beginVectorBounds(block *mir.Block) {
	clear(p.minLength)
	prev := p.predecessor[block.ID]
	if prev == nil || len(prev.Operations) < 2 {
		return
	}
	t := prev.Terminator
	if t.Kind != mir.TerminatorSwitch || t.SwitchKind != "bool" || len(t.Successors) != 2 || t.Successors[0] != block.ID || t.Successors[1] == block.ID || len(t.SwitchOperands) != 1 {
		return
	}
	ops := prev.Operations
	length, cmp := ops[len(ops)-2], ops[len(ops)-1]
	if length.Kind != mir.OperationViewLength || len(length.Operands) != 1 || cmp.Kind != mir.OperationBinary || cmp.Operator != ">=" || cmp.OwnerType != hir.TypeUSize || len(cmp.Operands) != 2 {
		return
	}
	test, lhs, rhs, view := t.SwitchOperands[0], cmp.Operands[0], cmp.Operands[1], length.Operands[0]
	if test.Kind != mir.OperandLocal || test.Local != cmp.DestinationLocal || lhs.Kind != mir.OperandLocal || lhs.Local != length.DestinationLocal || rhs.Kind != mir.OperandUSize || view.Kind != mir.OperandLocal {
		return
	}
	if p.addresses[view.Local] != 0 || view.Local == test.Local || view.Local == lhs.Local {
		return
	}
	if p.minLength == nil {
		p.minLength = map[mir.LocalID]uint64{}
	}
	p.minLength[view.Local] = rhs.U64
}

func (p *proofPlan) fullVector(o mir.Operation, n int) bool {
	if o.Operator != "simd::read" || len(o.Operands) != 2 || n <= 0 {
		return false
	}
	v, i := o.Operands[0], o.Operands[1]
	if v.Kind != mir.OperandLocal || i.Kind != mir.OperandUSize {
		return false
	}
	size := p.minLength[v.Local]
	return i.U64 <= size && uint64(n) <= size-i.U64
}
