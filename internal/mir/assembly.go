package mir

import (
	"fmt"
	"github.com/0disoft/fairyc/internal/hir"
)

func (l *functionLowerer) lowerAssembly(e *hir.Expression) (Operand, error) {
	if e.UnsafeScope == nil {
		return Operand{}, fmt.Errorf("asm missing unsafe scope")
	}
	op := Operation{Kind: OperationAssembly, Symbol: hir.NoSymbol, Operator: e.Operator, Field: e.Value, Variant: e.Variant, Fields: e.Fields}
	for i := range e.Children {
		arg, err := l.lowerExpression(&e.Children[i])
		if err != nil {
			return Operand{}, err
		}
		if arg.Kind != OperandLocal {
			arg = l.freezeScalarOperand(arg, e.Children[i].Span)
		}
		op.Operands = append(op.Operands, arg)
	}
	return l.appendPointerOperation(e, op), nil
}

func ValidAssembly(op Operation, types []hir.Type) bool {
	if op.Kind != OperationAssembly || len(types) != len(op.Operands) || op.Symbol != hir.NoSymbol || op.Entity == "" || op.UnsafeScope.Source == "" ||
		op.OwnerType != (hir.Type{}) || op.IndexType != (hir.Type{}) || op.SourceForm != "" || op.Destination != "" || op.ProjectionEntity != "" ||
		op.DropFlagEntity != "" || op.FlagClearedFirst || op.MovePayload || len(op.TrapCategories) != 0 || op.ExitKind != "" ||
		(op.Type == hir.TypeVoid && op.DestinationLocal != NoLocal) || (op.Type != hir.TypeVoid && op.DestinationLocal < 0) {
		return false
	}
	for _, operand := range op.Operands {
		if operand.Kind != OperandLocal || operand.Local < 0 {
			return false
		}
	}
	return hir.ValidAssembly(op.Field, op.Operator, op.Variant, op.Fields, op.Type, types)
}
