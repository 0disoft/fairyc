package mir

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
)

func (l *functionLowerer) lowerScalarCast(expression *hir.Expression) (Operand, error) {
	if expression.Operator != "as" || expression.TargetType != expression.Type || len(expression.Children) != 1 ||
		!hir.ValuePreservingIntegerCast(expression.Children[0].Type, expression.Type) {
		return Operand{}, fmt.Errorf("malformed value-preserving integer cast")
	}
	operand, err := l.lowerExpression(&expression.Children[0])
	if err != nil {
		return Operand{}, err
	}
	if operand.Kind == OperandInvalid {
		return Operand{}, fmt.Errorf("value-preserving integer cast has no operand value")
	}
	destination := l.newTemporary()
	l.appendOperation(Operation{
		Kind: OperationScalarCast, Span: expression.Span, DestinationLocal: destination,
		Operands: []Operand{operand}, OwnerType: expression.Children[0].Type,
		Type: expression.Type, Operator: expression.Operator,
	})
	return Operand{Kind: OperandLocal, Local: destination}, nil
}

func (l *functionLowerer) lowerRawAddressCast(expression *hir.Expression) (Operand, error) {
	if expression.Operator != "as" || expression.TargetType != expression.Type || expression.UnsafeScope == nil || len(expression.Children) != 1 {
		return Operand{}, fmt.Errorf("malformed raw-address cast")
	}
	borrow := &expression.Children[0]
	if borrow.Type == hir.SharedBorrow(hir.TypeStr) && expression.Type == hir.RawPointer(hir.TypeU8, false) {
		value, err := l.lowerExpression(borrow)
		if err != nil {
			return Operand{}, err
		}
		if value.Kind != OperandString && value.Kind != OperandLocal {
			return Operand{}, fmt.Errorf("string data address source has invalid operand kind %q", value.Kind)
		}
		return l.appendPointerOperation(expression, Operation{
			Kind: OperationStrDataAddress, Operands: []Operand{value},
			OwnerType: borrow.Type, Operator: expression.Operator,
		}), nil
	}
	byteSliceElement, byteSliceMutable, byteSliceBorrow := hir.BorrowElement(borrow.Type)
	bytePointerElement, bytePointerMutable, bytePointer := hir.RawPointerElement(expression.Type)
	if byteSliceBorrow && byteSliceElement == hir.TypeByteSlice &&
		bytePointer && bytePointerElement == hir.TypeU8 && (byteSliceMutable || !bytePointerMutable) {
		value, err := l.lowerExpression(borrow)
		if err != nil {
			return Operand{}, err
		}
		if value.Kind != OperandByteString && value.Kind != OperandLocal {
			return Operand{}, fmt.Errorf("byte-slice data address source has invalid operand kind %q", value.Kind)
		}
		return l.appendPointerOperation(expression, Operation{
			Kind: OperationByteSliceDataAddress, Operands: []Operand{value},
			OwnerType: borrow.Type, Operator: expression.Operator,
		}), nil
	}
	if borrow.Type == hir.SharedBorrow(hir.TypeCStr) && expression.Type == hir.RawPointer(hir.TypeU8, false) {
		value, err := l.lowerExpression(borrow)
		if err != nil {
			return Operand{}, err
		}
		if value.Kind != OperandCString && value.Kind != OperandLocal {
			return Operand{}, fmt.Errorf("C string data address source has invalid operand kind %q", value.Kind)
		}
		return l.appendPointerOperation(expression, Operation{
			Kind: OperationCStrDataAddress, Operands: []Operand{value},
			OwnerType: borrow.Type, Operator: expression.Operator,
		}), nil
	}
	if borrow.Kind == hir.ExpressionPath && borrow.Symbol != hir.NoSymbol {
		sourceElement, sourceMutable, sourceBorrow := hir.BorrowElement(borrow.Type)
		targetElement, targetMutable, targetPointer := hir.RawPointerElement(expression.Type)
		if sourceBorrow && targetPointer && (targetElement == sourceElement || targetElement == hir.TypeVoid) &&
			(sourceMutable || !targetMutable) {
			value, err := l.lowerExpression(borrow)
			if err != nil {
				return Operand{}, err
			}
			if value.Kind != OperandLocal {
				return Operand{}, fmt.Errorf("raw borrow pointer source has invalid operand kind %q", value.Kind)
			}
			return l.appendPointerOperation(expression, Operation{
				Kind: OperationRawBorrowPointer, Operands: []Operand{value},
				OwnerType: borrow.Type, Operator: expression.Operator,
			}), nil
		}
	}
	if borrow.Kind != hir.ExpressionPrefix || (borrow.Operator != "&" && borrow.Operator != "&mut") || len(borrow.Children) != 1 {
		return Operand{}, fmt.Errorf("raw-address cast source is not a direct borrow")
	}
	place := &borrow.Children[0]
	if place.Kind != hir.ExpressionPath || place.Symbol == hir.NoSymbol {
		return Operand{}, fmt.Errorf("raw-address cast source is not a direct local place")
	}
	element, _, pointer := hir.RawPointerElement(expression.Type)
	if !pointer || element != place.Type && element != hir.TypeVoid {
		return Operand{}, fmt.Errorf("raw-address cast type %q does not match place type %q", expression.Type, place.Type)
	}
	return l.appendPointerOperation(expression, Operation{
		Kind: OperationRawAddress, Operands: []Operand{{Kind: OperandLocal, Local: LocalID(place.Symbol)}},
		OwnerType: place.Type, Operator: borrow.Operator,
	}), nil
}

func (l *functionLowerer) lowerBorrowedViewFromRawParts(expression *hir.Expression) (Operand, error) {
	if expression.UnsafeScope == nil || len(expression.Children) != 3 {
		return Operand{}, fmt.Errorf("malformed borrowed-view raw-parts construction")
	}
	operationKind := OperationInvalid

	switch {
	case expression.Operator == "str::from_raw_parts" && expression.Type == hir.SharedBorrow(hir.TypeStr):
		operationKind = OperationStrFromRawParts

	case expression.Operator == "CStr::from_raw_parts" && expression.Type == hir.SharedBorrow(hir.TypeCStr):
		operationKind = OperationCStrFromRawParts

	case expression.Operator == "byte_slice::from_raw_parts" && expression.Type == hir.SharedBorrow(hir.TypeByteSlice):
		operationKind = OperationByteSliceFromRawParts

	case expression.Operator == "byte_slice::from_raw_parts_mut" && expression.Type == hir.MutableBorrow(hir.TypeByteSlice):
		operationKind = OperationMutByteSliceFromRawParts

	default:
		return Operand{}, fmt.Errorf("unsupported borrowed-view raw-parts constructor %q with result %q", expression.Operator, expression.Type)
	}

	operands := make([]Operand, 0, len(expression.Children))
	for index := range expression.Children {
		operand, err := l.lowerExpression(&expression.Children[index])
		if err != nil {
			return Operand{}, err
		}
		if operand.Kind == OperandInvalid {
			return Operand{}, fmt.Errorf("borrowed-view raw-parts argument %d has no value", index)
		}
		// The length expression can rebind the already evaluated data pointer.
		if index == 1 && operand.Kind == OperandLocal {
			operand = l.freezeScalarOperand(operand, expression.Children[index].Span)
		}
		operands = append(operands, operand)
	}

	return l.appendPointerOperation(expression, Operation{
		Kind: operationKind, Operands: operands,
		OwnerType: expression.Children[0].Type, Operator: expression.Operator,
	}), nil
}

func (l *functionLowerer) appendPointerOperation(expression *hir.Expression, op Operation) Operand {
	op.Entity = sourceEntity(op.Kind.String(), expression.Span)
	op.Span = expression.Span
	if op.Kind == OperationRawStore || (op.Kind == OperationMemory || op.Kind == OperationAssembly) && expression.Type == hir.TypeVoid {
		op.DestinationLocal = NoLocal
	} else {
		op.DestinationLocal = l.newTemporary()
	}
	op.Type = expression.Type
	op.UnsafeScope = *expression.UnsafeScope
	l.appendOperation(op)
	l.result.UnsafeOperations = append(l.result.UnsafeOperations, UnsafeOperation{
		Entity:           op.Entity,
		SourceSpanEntity: sourceEntity("span", op.Span),
		ScopeEntity:      sourceEntity("unsafe-scope", op.UnsafeScope),
	})
	return Operand{Kind: OperandLocal, Local: op.DestinationLocal}
}
