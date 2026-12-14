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

func checkCXX23Subset(ctx context.Context, functions []mir.Function, foreign []mir.ForeignFunction, reachableForeign map[hir.SymbolID]struct{}, structures []structCType, structureIndices map[hir.Type]int) error {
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
	recordTags := make(map[string]bool)
	for _, structure := range structures {
		definition := structure.definition
		if definition.ReprC {
			if strings.HasPrefix(definition.Name, "fy_") {
				return CXX23SubsetError{definition.Span, fmt.Sprintf("record tag %q in the reserved generated namespace", definition.Name)}
			}
			if err := validateCXXRecordNames(definition.Name, definition.Fields); err != nil {
				return CXX23SubsetError{definition.Span, fmt.Sprintf("the C representation of record %q (%v)", definition.Name, err)}
			}
			recordTags[definition.Name] = true
		}
		for _, field := range definition.Fields {
			if !supportedType(field.Type) {
				return CXX23SubsetError{field.Span, "record field type " + field.Type.String()}
			}
		}
	}
	callIssues := make(map[hir.SymbolID]string, len(reachableForeign))
	for _, function := range foreign {
		if _, reached := reachableForeign[function.Symbol]; reached {
			callIssues[function.Symbol] = cxx23ForeignCallIssue(function, recordTags)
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
		if err := checkCXX23FunctionBody(ctx, fn, callIssues, supportedType); err != nil {
			return err
		}
		if len(fn.Resources) != 0 || len(fn.Loans) != 0 || len(fn.DropFlags) != 0 ||
			len(fn.RegionValues) != 0 || len(fn.ReturnOrigins) != 0 {
			return CXX23SubsetError{fn.Span, "resource, borrow, region, or unsafe semantics"}
		}
	}
	return nil
}

func cxx23ForeignCallIssue(function mir.ForeignFunction, recordTags map[string]bool) string {
	name := function.LinkName
	if name == "main" || strings.HasPrefix(name, "fy_") || !validCIdentifier(name, cIdentifierFileScope) ||
		cxxReservedIdentifier(name) || cxxStandardHeaderName(name) || recordTags[name] {
		return fmt.Sprintf("foreign C symbol %q (reserved identifier or record tag)", name)
	}
	if _, ok := fixedWidthForeignCType(function.ResultType); !ok {
		return fmt.Sprintf("foreign C result type %q", function.ResultType)
	}
	for _, param := range function.ParameterTypes {
		if _, ok := fixedWidthForeignCType(param); !ok {
			return fmt.Sprintf("foreign C parameter type %q", param)
		}
	}
	return ""
}

func checkCXX23FunctionBody(ctx context.Context, fn mir.Function, foreign map[hir.SymbolID]string, supportedType func(hir.Type) bool) error {
	if mir.HasParallel(&fn) {
		return fmt.Errorf("parallel requires Linux C11")
	}
	var unsetType hir.Type
	// MIR verification checks each call's source and unsafe scope. Consume only
	// the provenance entries belonging to calls admitted by this subset.
	pendingUnsafe := make(map[string]bool, len(fn.UnsafeOperations))
	for _, operation := range fn.UnsafeOperations {
		pendingUnsafe[operation.Entity] = true
	}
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
			issue, external := foreign[term.Callee]
			if external || term.ForeignABI != "" {
				if !external || term.ForeignABI != "C" || !pendingUnsafe[term.Entity] {
					return CXX23SubsetError{span, "foreign calls without verified C ABI and unsafe provenance"}
				}
				if issue != "" {
					return CXX23SubsetError{span, issue}
				}
				delete(pendingUnsafe, term.Entity)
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
	if len(pendingUnsafe) != 0 {
		return CXX23SubsetError{fn.Span, "unsafe operations other than fixed-width integer C calls"}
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
