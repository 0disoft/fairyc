package cbackend

import (
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func (e *emissionAnalysis) cFunctionResultType(value hir.Type) (string, error) {
	if value == hir.TypeVoid {
		return "void", nil
	}
	return e.cValueType(value)
}

func cOperand(operand mir.Operand) (string, error) {
	switch operand.Kind {
	case mir.OperandLocal:
		if operand.Local < 0 {
			return "", fmt.Errorf("local operand has invalid id %d", operand.Local)
		}
		return fmt.Sprintf("fy_l_%d", operand.Local), nil
	case mir.OperandI32:
		return cI32(operand.I32), nil
	case mir.OperandI64:
		return cI64(operand.I64), nil
	case mir.OperandU8:
		return fmt.Sprintf("UINT8_C(%d)", operand.U64), nil
	case mir.OperandU32:
		return fmt.Sprintf("UINT32_C(%d)", operand.U64), nil
	case mir.OperandStorageScalar:
		if operand.ValidStorageScalar() {
			switch operand.Type {
			case hir.TypeF32:
				return "(" + strconv.FormatFloat(float64(math.Float32frombits(uint32(operand.U64))), 'x', -1, 32) + "f)", nil
			case hir.TypeF64:
				return "(" + strconv.FormatFloat(math.Float64frombits(operand.U64), 'x', -1, 64) + ")", nil
			}
		}
		typ, ok := integerTransportCType(operand.Type)
		if !ok || !operand.ValidStorageScalar() {
			return "", fmt.Errorf("invalid scalar storage operand")
		}
		value := cI64(operand.I64)
		if _, neg, _ := hir.ExtraIntegerBounds(operand.Type); neg == 0 {
			value = fmt.Sprintf("UINT64_C(%d)", operand.U64)
		}
		return fmt.Sprintf("((%s)%s)", typ, value), nil
	case mir.OperandUSize:
		return fmt.Sprintf("((uintptr_t)UINT64_C(%d))", operand.U64), nil
	case mir.OperandNull:
		return "((void *)0)", nil
	case mir.OperandByteString:
		if operand.Type != hir.SharedBorrow(hir.TypeByteSlice) {
			return "", fmt.Errorf("byte-string operand has invalid static storage")
		}
		return fmt.Sprintf("(fy_byte_slice){ .data = %s, .length = ((uintptr_t)UINT64_C(%d)) }", byteStringStorageSymbol(operand.StaticData), len(operand.StaticData)), nil
	case mir.OperandString:
		if operand.Type != hir.SharedBorrow(hir.TypeStr) || !utf8.ValidString(operand.StaticData) {
			return "", fmt.Errorf("string operand has invalid static storage")
		}
		return fmt.Sprintf("(fy_str){ .data = %s, .length = ((uintptr_t)UINT64_C(%d)) }", stringStorageSymbol(operand.StaticData), len(operand.StaticData)), nil
	case mir.OperandCString:
		if operand.Type != hir.SharedBorrow(hir.TypeCStr) || !validCStringStorage(operand.StaticData) {
			return "", fmt.Errorf("C string operand has invalid static storage")
		}
		return cStringStorageSymbol(operand.StaticData), nil
	default:
		return "", fmt.Errorf("unsupported scalar operand kind %q", operand.Kind)
	}
}

func isRawPointer(value hir.Type) bool {
	_, _, pointer := hir.RawPointerElement(value)
	return pointer
}

func isUnsignedZero(operand mir.Operand) bool {
	switch operand.Kind {
	case mir.OperandU8, mir.OperandU32, mir.OperandUSize:
		return operand.U64 == 0
	default:
		return false
	}
}

func cI32(value int32) string {
	if value == -2147483648 {
		return "INT32_MIN"
	}
	if value < 0 {
		return fmt.Sprintf("(-INT32_C(%d))", -int64(value))
	}
	return fmt.Sprintf("INT32_C(%d)", value)
}
