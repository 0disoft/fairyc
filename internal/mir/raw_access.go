package mir

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
)

func (l *functionLowerer) lowerRawLoad(expr *hir.Expression, pointer Operand) (Operand, error) {
	if expr.UnsafeScope == nil || pointer.Kind != OperandLocal || !hir.CheckedArithmeticType(expr.Type) {
		return Operand{}, fmt.Errorf("invalid raw load")
	}
	return l.appendPointerOperation(expr, Operation{Kind: OperationRawLoad, Symbol: hir.NoSymbol, Operator: "*", OwnerType: expr.Children[0].Type, Operands: []Operand{pointer}}), nil
}

// ValidRawAccessShape checks the closed scalar subset. Verification also
// checks the operand locals against their definitions and unsafe evidence.
func ValidRawAccessShape(op Operation) bool {
	elem, mutable, raw := hir.RawPointerElement(op.OwnerType)
	if !raw || elem != op.Type || !hir.CheckedArithmeticType(elem) ||
		op.Operator != "*" || op.UnsafeScope.Source == "" || op.Entity == "" ||
		op.Symbol != hir.NoSymbol || op.Field != "" || len(op.Fields) != 0 || op.IndexType != hir.ParseType("") ||
		op.Destination != "" || op.ProjectionEntity != "" || op.DropFlagEntity != "" || op.Variant != "" ||
		op.MovePayload || op.FlagClearedFirst || len(op.TrapCategories) != 0 || op.SourceForm != "" || op.ExitKind != "" ||
		len(op.Operands) == 0 || op.Operands[0].Kind != OperandLocal || op.Operands[0].Local < 0 {
		return false
	}
	switch op.Kind {
	case OperationRawLoad:
		return op.DestinationLocal >= 0 && len(op.Operands) == 1
	case OperationRawStore:
		return mutable && op.DestinationLocal == NoLocal && len(op.Operands) == 2 && scalarOperandMatches(op.Operands[1], op.Type)
	}
	return false
}
