package mir

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
)

func (l *functionLowerer) lowerPointerArithmetic(e *hir.Expression) (Operand, error) {
	if e.UnsafeScope == nil || len(e.Children) != 2 {
		return Operand{}, fmt.Errorf("malformed pointer arithmetic")
	}
	var kind OperationKind
	switch e.Operator {
	case "ptr_offset":
		kind = OperationPointerOffset
	case "ptr_byte_offset":
		kind = OperationPointerByteOffset
	case "ptr_distance":
		kind = OperationPointerDistance
	default:
		return Operand{}, fmt.Errorf("unknown pointer operation %q", e.Operator)
	}
	base, err := l.lowerExpression(&e.Children[0])
	if err != nil || l.blockTerminated(l.current) {
		return Operand{}, err
	}
	// The second expression may rebind the first operand.
	base = l.freezeScalarOperand(base, e.Children[0].Span)
	second, err := l.lowerExpression(&e.Children[1])
	if err != nil || l.blockTerminated(l.current) {
		return Operand{}, err
	}
	return l.appendPointerOperation(e, Operation{Kind: kind, Operator: e.Operator, Symbol: hir.NoSymbol,
		OwnerType: e.Children[0].Type, IndexType: e.Children[1].Type, Operands: []Operand{base, second}}), nil
}

// ValidPointerArithmetic checks the exact input, unit and result types.
// The verifier additionally checks both operand definitions and unsafe scope.
func ValidPointerArithmetic(op Operation) bool {
	elem, mutable, raw := hir.RawPointerElement(op.OwnerType)
	if !raw || !hir.CheckedArithmeticType(elem) || len(op.Operands) != 2 ||
		op.DestinationLocal < 0 || op.Operands[0].Kind != OperandLocal || op.Operands[0].Local < 0 ||
		op.UnsafeScope.Source == "" || op.Entity == "" || op.Symbol != hir.NoSymbol ||
		op.Field != "" || len(op.Fields) != 0 || op.Variant != "" || op.MovePayload || op.FlagClearedFirst ||
		op.ProjectionEntity != "" || op.DropFlagEntity != "" || op.Destination != "" ||
		len(op.TrapCategories) != 0 || op.SourceForm != "" || op.ExitKind != "" {
		return false
	}
	arg := op.Operands[1]
	if op.Kind == OperationPointerDistance {
		return op.Operator == "ptr_distance" && arg.Kind == OperandLocal && arg.Local >= 0 && op.IndexType == op.OwnerType && op.Type == hir.TypeI64
	}
	if (op.IndexType != hir.TypeI64 && op.IndexType != hir.TypeUSize) || !scalarOperandMatches(arg, op.IndexType) {
		return false
	}
	switch op.Kind {
	case OperationPointerOffset:
		return op.Operator == "ptr_offset" && op.Type == op.OwnerType
	case OperationPointerByteOffset:
		return op.Operator == "ptr_byte_offset" && op.Type == hir.RawPointer(hir.TypeU8, mutable)
	}
	return false
}
