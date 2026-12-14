package mir

import (
	"fmt"
	"github.com/0disoft/fairyc/internal/hir"
	"strings"
)

func (l *functionLowerer) lowerMemory(e *hir.Expression) (Operand, error) {
	params, result, safe := hir.TypedMemorySignature(e.Operator, e.TargetType)
	if params == nil || len(params) != len(e.Children) || result != e.Type || (!safe && e.UnsafeScope == nil) {
		return Operand{}, fmt.Errorf("invalid memory intrinsic")
	}
	op := Operation{Kind: OperationMemory, OwnerType: e.TargetType, Operator: e.Operator, Symbol: hir.NoSymbol, Span: e.Span, DestinationLocal: NoLocal, Type: result}
	if e.Cooked == "spawn" || e.Cooked == "spawn.join" {
		op.Parallel = e.Cooked
	}
	for i := range e.Children {
		child := &e.Children[i]
		arg, err := l.lowerExpression(child)
		if err != nil || l.blockTerminated(l.current) {
			return Operand{}, err
		}
		if i+1 < len(params) && arg.Kind == OperandLocal && !(i == 0 && strings.HasPrefix(e.Operator, "atomic_local::")) {
			arg = l.freezeScalarOperand(arg, child.Span)
		}
		op.Operands = append(op.Operands, arg)
	}
	if !safe {
		return l.appendPointerOperation(e, op), nil
	}
	if result != hir.TypeVoid {
		op.DestinationLocal = l.newTemporary()
	}
	l.appendOperation(op)
	return Operand{Kind: OperandLocal, Local: op.DestinationLocal}, nil
}

func ValidMemory(op Operation, types []hir.Type) bool {
	params, result, safe := hir.TypedMemorySignature(op.Operator, op.OwnerType)
	if op.Kind != OperationMemory || op.IndexType != hir.ParseType("") ||
		op.Field != "" || len(op.Fields) != 0 || op.Destination != "" || op.ProjectionEntity != "" || op.DropFlagEntity != "" ||
		op.Variant != "" || op.MovePayload || op.FlagClearedFirst || len(op.TrapCategories) != 0 || op.SourceForm != "" || op.ExitKind != "" ||
		params == nil || len(params) != len(op.Operands) || len(types) != len(params) || op.Type != result || op.Symbol != hir.NoSymbol ||
		(result == hir.TypeVoid && op.DestinationLocal != NoLocal) || (result != hir.TypeVoid && op.DestinationLocal < 0) ||
		(safe && (op.UnsafeScope != (hir.Span{}) || op.Entity != "")) || (!safe && (op.UnsafeScope.Source == "" || op.Entity == "")) {
		return false
	}
	if strings.HasPrefix(op.Operator, "atomic_local::") && (len(op.Operands) == 0 || op.Operands[0].Kind != OperandLocal) {
		return false
	}
	for i, t := range types {
		if !hir.MemoryArgument(op.Operator, i, params[i], t) {
			return false
		}
	}
	return true
}
