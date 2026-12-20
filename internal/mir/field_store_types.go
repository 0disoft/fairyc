package mir

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
)

// Operand annotations alone cannot grant writes to an unrelated local.
// Conflicts are errors: an absent type map would disable Region/type checks.
func fieldStoreLocalTypes(function *Function, functions map[hir.SymbolID]*Function, foreign map[hir.SymbolID]*ForeignFunction) (map[LocalID]hir.Type, error) {
	return fieldStoreLocalTypesMode(function, functions, foreign, false)
}

func fieldStoreLocalTypesMode(function *Function, functions map[hir.SymbolID]*Function, foreign map[hir.SymbolID]*ForeignFunction, force bool) (map[LocalID]hir.Type, error) {
	needed := force || hir.IsClosureI32(function.ResultType)
	for _, typ := range function.ParameterTypes {
		needed = needed || typ == hir.TypeRegion || hir.IsClosureI32(typ)
	}
	for _, block := range function.Blocks {
		needed = needed || block.Terminator.Kind == TerminatorClosureCall
		for _, op := range block.Operations {
			needed = needed || op.Kind == OperationScalarCast && hir.F32Cast(op.OwnerType, op.Type)
			needed = needed || op.Kind == OperationClosureCreate || op.Kind == OperationRawLoad || op.Kind == OperationPointerOffset || op.Kind == OperationPointerByteOffset || op.Kind == OperationPointerDistance || op.Kind == OperationPointerToAddress || op.Kind == OperationAddressToPointer || op.Kind == OperationAssembly || op.Kind == OperationMemory || op.Kind == OperationPointerCast || op.Kind == OperationPointerWithAddress || op.Kind == OperationRawStore
			needed = needed || op.Kind == OperationOptionPayload || op.Kind == OperationResultPayload || op.Kind == OperationCCallback || op.Kind == OperationArrayConstruct || op.Kind == OperationArrayIndex || op.Kind == OperationArrayIndexStore || op.Kind == OperationArrayIndexCheck || op.Kind == OperationArrayLength || op.Kind == OperationFieldBorrow || op.Kind == OperationFieldStore || op.Kind == OperationDerefStore || op.Kind == OperationStorageElementAddress || op.Kind == OperationStorageBorrow || op.Kind == OperationStorageBorrowMut || op.Kind == OperationSharedReborrow || op.Kind == OperationViewSlice || op.Kind == OperationArrayBorrowView || op.Kind == OperationViewIndex || op.Kind == OperationViewElementBorrow || op.Kind == OperationViewIndexStore || op.Kind == OperationViewIndexCheck || op.Kind == OperationViewSliceCheck || op.Kind == OperationViewLength || op.Kind == OperationViewEmpty || op.Kind == OperationRegionPlace
		}
	}
	if !needed {
		return nil, nil
	}
	types := make(map[LocalID]hir.Type)
	type localCopy struct {
		source, destination LocalID
		next                int
	}
	var copies []localCopy
	var ready []LocalID
	var conflict error
	set := func(local LocalID, typ hir.Type) bool {
		if local < 0 || typ == hir.ParseType("") || typ == hir.TypeInvalid {
			return false
		}
		if previous, exists := types[local]; exists {
			if previous != typ {
				types[local] = hir.TypeInvalid
				if conflict == nil {
					conflict = fmt.Errorf("local %d has conflicting types %q and %q", local, previous, typ)
				}
			}
			return false
		}
		types[local] = typ
		if len(copies) > 0 {
			ready = append(ready, local)
		}
		return true
	}
	for index, local := range function.Parameters {
		if index < len(function.ParameterTypes) {
			set(local, function.ParameterTypes[index])
		}
	}
	for _, resource := range function.Resources {
		set(LocalID(resource.Symbol), resource.Type)
	}
	for _, block := range function.Blocks {
		for _, op := range block.Operations {
			typ := hir.TypeInvalid
			switch op.Kind {
			case OperationAssign, OperationInitialize:
				if len(op.Operands) == 1 {
					operand := op.Operands[0]
					typ = fieldStoreOperandType(operand, types)
					if operand.Kind == OperandLocal && typ == hir.ParseType("") && op.DestinationLocal >= 0 {
						copies = append(copies, localCopy{source: operand.Local, destination: op.DestinationLocal})
					}
				}
			case OperationStrDataAddress, OperationByteSliceDataAddress, OperationCStrDataAddress, OperationRawAddress, OperationRawLoad, OperationPointerOffset, OperationPointerByteOffset, OperationPointerDistance,
				OperationPointerToAddress, OperationAddressToPointer, OperationAssembly, OperationMemory, OperationPointerCast, OperationPointerWithAddress, OperationRawBorrowPointer, OperationCCallback, OperationClosureCreate, OperationUnary, OperationBinary, OperationScalarCast, OperationSharedReborrow,
				OperationResultConstruct, OperationResultPayload, OperationOptionConstruct, OperationOptionPayload,
				OperationEnumConstruct, OperationEnumPayload, OperationStructConstruct, OperationResourceConstruct,
				OperationFieldRead, OperationFieldBorrow, OperationArrayConstruct, OperationArrayBorrowView,
				OperationArrayLength, OperationArrayIndex, OperationViewLength, OperationViewEmpty,
				OperationViewIndex, OperationViewElementBorrow, OperationViewSlice, OperationStorageLayout, OperationStorageTake,
				OperationStorageBorrow, OperationStorageBorrowMut, OperationStorageElementAddress, OperationRegionPlace:
				typ = op.Type
			}
			set(op.DestinationLocal, typ)
		}
		term := block.Terminator
		if term.Kind == TerminatorClosureCall {
			set(term.DestinationLocal, hir.TypeI32)
		}
		if term.Kind == TerminatorCall {
			if callee := functions[term.Callee]; callee != nil {
				set(term.DestinationLocal, callee.ResultType)
			} else if callee := foreign[term.Callee]; callee != nil {
				set(term.DestinationLocal, callee.ResultType)
			}
		}
	}
	// Only unresolved local copies need dependency edges. Already known copies
	// are handled during the scan, so straight-line code needs no worklist.
	heads := make(map[LocalID]int, len(copies))
	for index := len(copies) - 1; index >= 0; index-- {
		copies[index].next = heads[copies[index].source]
		heads[copies[index].source] = index + 1
	}
	for index := 0; index < len(ready); index++ {
		source := ready[index]
		for link := heads[source]; link != 0; link = copies[link-1].next {
			copy := copies[link-1]
			set(copy.destination, types[source])
		}
	}
	if conflict != nil {
		return nil, conflict
	}
	return types, nil
}

func fieldStoreOperandType(operand Operand, locals map[LocalID]hir.Type) hir.Type {
	switch operand.Kind {
	case OperandLocal:
		return locals[operand.Local]
	case OperandI32:
		if operand.Type == hir.TypeBool {
			if operand.I32 == 0 || operand.I32 == 1 {
				return hir.TypeBool
			}
			return hir.TypeInvalid
		}
		return hir.TypeI32
	case OperandNull:
		if _, _, raw := hir.RawPointerElement(operand.Type); raw {
			return operand.Type
		}
		return hir.TypeInvalid
	case OperandByteString:
		if operand.Type == hir.SharedBorrow(hir.TypeByteSlice) {
			return operand.Type
		}
		return hir.TypeInvalid
	case OperandI64:
		return hir.TypeI64
	case OperandU8:
		return hir.TypeU8
	case OperandU32:
		return hir.TypeU32
	case OperandStorageScalar:
		return operand.Type
	case OperandUSize:
		return hir.TypeUSize
	default:
		return hir.TypeInvalid
	}
}

// LocalTypes recovers the same local types used by the verifier, including
// forward copies across blocks. Callers must verify the program first.
func LocalTypes(f *Function, functions map[hir.SymbolID]*Function, foreign map[hir.SymbolID]*ForeignFunction) (map[LocalID]hir.Type, error) {
	return fieldStoreLocalTypesMode(f, functions, foreign, true)
}
