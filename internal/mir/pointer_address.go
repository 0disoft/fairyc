package mir

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
)

func (l *functionLowerer) lowerPointerAddress(e *hir.Expression) (Operand, error) {
	kind, count := OperationInvalid, 1
	switch e.Operator {
	case "ptr_cast":
		kind = OperationPointerCast
	case "ptr_to_addr":
		kind = OperationPointerToAddress
	case "ptr_from_addr":
		kind = OperationAddressToPointer
	case "ptr_with_addr":
		kind, count = OperationPointerWithAddress, 2
	}
	if kind == OperationInvalid || e.UnsafeScope == nil || len(e.Children) != count {
		return Operand{}, fmt.Errorf("malformed pointer address conversion")
	}
	operands := make([]Operand, 0, count)
	for i := range e.Children {
		v, err := l.lowerExpression(&e.Children[i])
		if err != nil || l.blockTerminated(l.current) {
			return Operand{}, err
		}
		if i == 0 && count == 2 {
			v = l.freezeScalarOperand(v, e.Children[i].Span)
		}
		operands = append(operands, v)
	}
	return l.appendPointerOperation(e, Operation{Kind: kind, Operator: e.Operator, Symbol: hir.NoSymbol,
		OwnerType: e.Children[0].Type, Operands: operands}), nil
}

func ValidPointerAddress(op Operation) bool {
	if op.DestinationLocal < 0 || op.UnsafeScope.Source == "" || op.Entity == "" || op.Symbol != hir.NoSymbol ||
		op.Field != "" || len(op.Fields) != 0 || op.Variant != "" || op.MovePayload || op.FlagClearedFirst ||
		op.ProjectionEntity != "" || op.DropFlagEntity != "" || op.Destination != "" || op.IndexType != hir.ParseType("") ||
		len(op.TrapCategories) != 0 || op.SourceForm != "" || op.ExitKind != "" || len(op.Operands) == 0 {
		return false
	}
	if op.Kind == OperationPointerCast {
		return op.Operator == "ptr_cast" && len(op.Operands) == 1 && op.Operands[0].Kind == OperandLocal &&
			op.Operands[0].Local >= 0 && hir.ValidRawPointerCast(op.OwnerType, op.Type)
	}
	pointer := op.OwnerType
	if op.Kind == OperationAddressToPointer {
		pointer = op.Type
	}
	elem, _, raw := hir.RawPointerElement(pointer)
	if !raw || !hir.CheckedArithmeticType(elem) {
		return false
	}
	first := op.Operands[0]
	if op.Kind == OperationAddressToPointer {
		return op.Operator == "ptr_from_addr" && op.OwnerType == hir.TypeUSize && len(op.Operands) == 1 && scalarOperandMatches(first, hir.TypeUSize)
	}
	if first.Kind != OperandLocal || first.Local < 0 {
		return false
	}
	switch op.Kind {
	case OperationPointerToAddress:
		return op.Operator == "ptr_to_addr" && op.Type == hir.TypeUSize && len(op.Operands) == 1
	case OperationPointerWithAddress:
		return op.Operator == "ptr_with_addr" && op.Type == op.OwnerType && len(op.Operands) == 2 && scalarOperandMatches(op.Operands[1], hir.TypeUSize)
	}
	return false
}
