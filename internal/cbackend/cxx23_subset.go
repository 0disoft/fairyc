package cbackend

import (
	"context"
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// CXX23SubsetError identifies a verified MIR feature outside the C++23 preview.
type CXX23SubsetError struct {
	Span    hir.Span
	Feature string
}

func (err CXX23SubsetError) Error() string {
	return fmt.Sprintf("C++23 workspace emission does not support %s", err.Feature)
}

func checkCXX23Subset(ctx context.Context, functions []mir.Function, foreign map[hir.SymbolID]struct{}, structures []structCType, structureIndices map[hir.Type]int) error {
	var unsetType hir.Type
	supportedType := func(typ hir.Type) bool {
		if _, ok := structureIndices[typ]; ok {
			return true
		}
		if element, _, ok := hir.FixedArrayParts(typ); ok {
			return hir.FixedArrayScalarElement(element)
		}
		switch typ {
		case hir.TypeBool, hir.TypeI8, hir.TypeI16, hir.TypeI32, hir.TypeI64, hir.TypeISize,
			hir.TypeU8, hir.TypeU16, hir.TypeU32, hir.TypeU64, hir.TypeUSize:
			return true
		default:
			return false
		}
	}
	for _, structure := range structures {
		definition := structure.definition
		if definition.ReprC {
			if strings.HasPrefix(definition.Name, "fy_") {
				return CXX23SubsetError{definition.Span, fmt.Sprintf("record tag %q in the reserved generated namespace", definition.Name)}
			}
			if err := validateCXXRecordNames(definition.Name, definition.Fields); err != nil {
				return CXX23SubsetError{definition.Span, fmt.Sprintf("the C representation of record %q (%v)", definition.Name, err)}
			}
		}
		for _, field := range definition.Fields {
			if !supportedType(field.Type) {
				return CXX23SubsetError{field.Span, "record field type " + field.Type.String()}
			}
		}
	}
	for _, fn := range functions {
		if err := ctx.Err(); err != nil {
			return err
		}
		if fn.ClosureTarget || fn.DropGlueFor != unsetType {
			return CXX23SubsetError{fn.Span, "closures or resource cleanup"}
		}
		if fn.ResultType != hir.TypeVoid && !supportedType(fn.ResultType) {
			return CXX23SubsetError{fn.Span, "result type " + fn.ResultType.String()}
		}
		for _, typ := range fn.ParameterTypes {
			if !supportedType(typ) {
				return CXX23SubsetError{fn.Span, "parameter type " + typ.String()}
			}
		}
		if err := checkCXX23FunctionBody(ctx, fn, foreign, supportedType); err != nil {
			return err
		}
		if len(fn.Resources) != 0 || len(fn.Loans) != 0 || len(fn.DropFlags) != 0 ||
			len(fn.RegionValues) != 0 || len(fn.UnsafeOperations) != 0 || len(fn.ReturnOrigins) != 0 {
			return CXX23SubsetError{fn.Span, "resource, borrow, region, or unsafe semantics"}
		}
	}
	return nil
}

func checkCXX23FunctionBody(ctx context.Context, fn mir.Function, foreign map[hir.SymbolID]struct{}, supportedType func(hir.Type) bool) error {
	var unsetType hir.Type
	for _, block := range fn.Blocks {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, op := range block.Operations {
			switch op.Kind {
			case mir.OperationAssign, mir.OperationUse, mir.OperationStructConstruct,
				mir.OperationFieldRead, mir.OperationFieldStore, mir.OperationArrayConstruct,
				mir.OperationArrayLength, mir.OperationArrayIndex, mir.OperationArrayIndexStore,
				mir.OperationArrayIndexCheck, mir.OperationUnary, mir.OperationBinary,
				mir.OperationArithmeticCheck, mir.OperationCheckedDivision, mir.OperationScalarCast:
			default:
				return CXX23SubsetError{cxxSourceSpan(op.Span, fn.Span), "MIR operation " + op.Kind.String()}
			}
			for _, typ := range [...]hir.Type{op.Type, op.OwnerType, op.IndexType} {
				if typ != unsetType && typ != hir.TypeVoid && !supportedType(typ) {
					return CXX23SubsetError{cxxSourceSpan(op.Span, fn.Span), "type " + typ.String()}
				}
			}
			if err := checkCXX23Operands(op.Operands, cxxSourceSpan(op.Span, fn.Span), supportedType); err != nil {
				return err
			}
		}
		term := block.Terminator
		span := cxxSourceSpan(term.Span, fn.Span)
		switch term.Kind {
		case mir.TerminatorGoto, mir.TerminatorTrap, mir.TerminatorUnreachable:
		case mir.TerminatorReturn:
			if term.ReturnValue.Kind != mir.OperandInvalid {
				if err := checkCXX23Operands([]mir.Operand{term.ReturnValue}, span, supportedType); err != nil {
					return err
				}
			}
		case mir.TerminatorCall:
			_, external := foreign[term.Callee]
			if external || term.ForeignABI != "" {
				return CXX23SubsetError{span, "foreign calls"}
			}
			if err := checkCXX23Operands(term.Arguments, span, supportedType); err != nil {
				return err
			}
		case mir.TerminatorSwitch:
			switch term.SwitchKind {
			case "bool", "assert", "checked-unary", "checked-arithmetic",
				"checked-division", "checked-shift", "checked-array-index":
			default:
				return CXX23SubsetError{span, "MIR switch " + term.SwitchKind}
			}
			if err := checkCXX23Operands(term.SwitchOperands, span, supportedType); err != nil {
				return err
			}
		default:
			return CXX23SubsetError{span, "MIR terminator " + string(term.Kind)}
		}
	}
	return nil
}

func checkCXX23Operands(operands []mir.Operand, span hir.Span, supportedType func(hir.Type) bool) error {
	var unsetType hir.Type
	for _, operand := range operands {
		switch operand.Kind {
		case mir.OperandLocal, mir.OperandI32, mir.OperandI64, mir.OperandU8,
			mir.OperandU32, mir.OperandUSize:
		default:
			return CXX23SubsetError{span, "MIR operand " + string(operand.Kind)}
		}
		if operand.Type != unsetType && !supportedType(operand.Type) {
			return CXX23SubsetError{span, "operand type " + operand.Type.String()}
		}
	}
	return nil
}

func cxxSourceSpan(span, fallback hir.Span) hir.Span {
	if span.Source == "" {
		return fallback
	}
	return span
}
