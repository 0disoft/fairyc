package cbackend

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
)

func canonicalCValueType(value hir.Type) hir.Type {
	if value == hir.TypeBool {
		return hir.TypeI32
	}
	return value
}

func fieldAggregateType(value hir.Type) hir.Type {
	if element, _, borrow := hir.BorrowElement(value); borrow {
		return element
	}
	return value
}

func isOptionI32(value hir.Type) bool {
	element, ok := hir.OptionElement(value)
	return ok && element == hir.TypeI32
}

func isResultI32I32(value hir.Type) bool {
	success, failure, ok := hir.ResultElements(value)
	return ok && success == hir.TypeI32 && failure == hir.TypeI32
}

func (e *emissionAnalysis) supportedCValueType(value hir.Type) bool {
	value = canonicalCValueType(value)
	if value == hir.SharedBorrow(hir.TypeByteSlice) || value == hir.MutableBorrow(hir.TypeByteSlice) || hir.NonByteIndexedView(value) ||
		value == hir.SharedBorrow(hir.TypeStr) || value == hir.SharedBorrow(hir.TypeCStr) {
		return true
	}
	if _, borrow := e.safeBorrowCType(value); borrow {
		return true
	}
	if hir.IsSIMD(value) || hir.IsClosureI32(value) || hir.IsCCallback(value) || value == hir.TypeU8 || value == hir.TypeI32 || value == hir.TypeI64 || value == hir.TypeU32 || value == hir.TypeUSize || hir.IsCScalar(value) || hir.IsFloatScalar(value) || hir.IsIntegerTransportScalar(value) || isOptionI32(value) || isResultI32I32(value) {
		return true
	}
	if _, array := e.arrayByType[value]; array {
		return true
	}
	if _, _, pointer := hir.RawPointerElement(value); pointer {
		_, err := e.localPointerType(value)
		return err == nil
	}
	_, resource := e.resourceByType[value]
	if resource {
		return true
	}
	if _, structure := e.structByType[value]; structure {
		return true
	}
	if _, enumeration := e.enumByType[value]; enumeration {
		return true
	}
	_, tagged := e.taggedByType[value]
	return tagged
}

func (e *emissionAnalysis) cValueType(value hir.Type) (string, error) {
	value = canonicalCValueType(value)
	if value == hir.TypeRegion {
		// Only verified internal parameters use this representation; Region is
		// deliberately absent from supportedCValueType for ordinary value storage.
		return "fy_region *", nil
	}
	if hir.IsSIMD(value) {
		if hir.SIMDBytes(value) == 32 {
			return "fy_simd256", nil
		}
		return "fy_simd128", nil
	}
	if hir.IsClosureI32(value) {
		return "fy_closure_i32", nil
	}
	if hir.IsCCallback(value) {
		return callbackTypeName(value), nil
	}
	if cType, ok := integerTransportCType(value); ok {
		return cType, nil
	}
	if transport, found := cScalarTransportForType(value); found {
		if _, available := e.cScalars[value]; !available {
			return "", fmt.Errorf("C scalar %q is unavailable for target %q", transport.targetName, e.targetSpec.ID)
		}
		return transport.cType, nil
	}
	if cType, borrow := e.safeBorrowCType(value); borrow {
		return cType, nil
	}
	if descriptor, _, view := indexedViewCType(value); view {
		return descriptor, nil
	}
	switch {
	case value == hir.SharedBorrow(hir.TypeStr):
		return "fy_str", nil
	case value == hir.SharedBorrow(hir.TypeCStr):
		return "const uint8_t *", nil
	case value == hir.TypeU8:
		return "uint8_t", nil
	case value == hir.TypeF32:
		return "float", nil
	case value == hir.TypeF64:
		return "double", nil
	case value == hir.TypeI64:
		return "int64_t", nil
	case value == hir.TypeI32:
		return "int32_t", nil
	case value == hir.TypeU32:
		return "uint32_t", nil
	case value == hir.TypeUSize:
		return "uintptr_t", nil
	case isRawPointer(value):
		return e.localPointerType(value)
	case isOptionI32(value):
		return "fy_option_i32", nil
	case isResultI32I32(value):
		return "fy_result_i32_i32", nil
	default:
		if index, found := e.arrayByType[value]; found {
			return e.arrayCTypeName(index), nil
		}
		if index, found := e.structByType[value]; found {
			return e.structCTypeName(index), nil
		}
		if index, found := e.enumByType[value]; found {
			return fmt.Sprintf("fy_enum_%d", index), nil
		}
		if index, found := e.resourceByType[value]; found {
			return fmt.Sprintf("fy_resource_%d", index), nil
		}
		if index, found := e.taggedByType[value]; found {
			return fmt.Sprintf("fy_tagged_%d", index), nil
		}
		return "", fmt.Errorf("unsupported C value type %q", value)
	}
}

func (e *emissionAnalysis) safeBorrowCType(value hir.Type) (string, bool) {
	element, mutable, borrow := hir.BorrowElement(value)
	if !borrow {
		return "", false
	}
	pointee := ""
	canonical := canonicalCValueType(element)
	if hir.IsCScalar(canonical) {
		var err error
		pointee, err = e.foreignCType(canonical, false)
		if err != nil {
			return "", false
		}
	} else if leaf, innerMutable, pointer := hir.RawPointerElement(canonical); pointer && mutable && innerMutable && hir.IsCScalar(leaf) {
		// Only a mutable slot containing an exact mutable C-scalar pointer.
		// In particular, this is T **, never the unsound const T ** conversion.
		var err error
		pointee, err = e.foreignCType(canonical, false)
		if err != nil {
			return "", false
		}
	} else if index, found := e.resourceByType[canonical]; found {
		pointee = fmt.Sprintf("fy_resource_%d", index)
	} else if index, found := e.arrayByType[canonical]; found {
		pointee = e.arrayCTypeName(index)
	} else if index, found := e.structByType[canonical]; found {
		if structHasClosureField(e.structTypes[index].definition) {
			return "", false
		}
		pointee = e.structCTypeName(index)
	} else {
		switch canonical {
		case hir.TypeU8:
			pointee = "uint8_t"
		case hir.TypeI64:
			pointee = "int64_t"
		case hir.TypeI32:
			pointee = "int32_t"
		case hir.TypeU32:
			pointee = "uint32_t"
		case hir.TypeUSize:
			pointee = "uintptr_t"
		}
	}
	if pointee == "" {
		return "", false
	}
	if mutable {
		return pointee + " *", true
	}
	return "const " + pointee + " *", true
}

func (e *emissionAnalysis) structCTypeName(index int) string {
	definition := e.structTypes[index].definition
	if definition.ReprC {
		return "struct " + e.cABIRecordPrefix + definition.Name
	}
	return fmt.Sprintf("fy_struct_%d", index)
}

// Keep internal atomic slot types separate from public C import admission.
func (e *emissionAnalysis) localPointerType(t hir.Type) (string, error) {
	elem, mut, ok := hir.RawPointerElement(t)
	if ok && mut {
		if elem == hir.TypeU64 {
			return "uint64_t *", nil
		}
		if inner, _, nested := hir.RawPointerElement(elem); nested && !hir.AtomicPointer(inner) {
			name, err := e.localPointerType(elem)
			if err == nil {
				return name + " *", nil
			}
		}
	}
	return e.foreignCType(t, false)
}
