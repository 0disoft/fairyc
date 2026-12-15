package mir

import "github.com/0disoft/fairyc/internal/hir"

func (v *operationVerifier) verifyPointerOperation(state verificationState, operation Operation, entity string) []VerificationError {
	var provenanceDetail string
	failures := appendVerificationErrors(nil, verifyOperands(state, operation.Operands, entity)...)
	switch operation.Kind {
	case OperationAssembly:
		types := make([]hir.Type, len(operation.Operands))
		for i, vv := range operation.Operands {
			types[i] = fieldStoreOperandType(vv, v.storeTypes)
		}
		if !ValidAssembly(operation, types) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "invalid assembly contract"})
		}
		provenanceDetail = "assembly lacks matching unsafe provenance"
	case OperationMemory:
		types := make([]hir.Type, len(operation.Operands))
		for i, arg := range operation.Operands {
			types[i] = fieldStoreOperandType(arg, v.storeTypes)
		}
		if !ValidMemory(operation, types) || operation.Operator == "simd::fma" && v.function.CPU != "fma" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "invalid memory intrinsic"})
		}
		if _, _, safe := hir.TypedMemorySignature(operation.Operator, operation.OwnerType); safe {
			if operation.DestinationLocal >= 0 {
				state.live[hir.SymbolID(operation.DestinationLocal)] = true
			}
			return failures
		}
		provenanceDetail = "memory operation lacks matching unsafe provenance"
	case OperationPointerToAddress, OperationAddressToPointer, OperationPointerCast, OperationPointerWithAddress:
		if !ValidPointerAddress(operation) || fieldStoreOperandType(operation.Operands[0], v.storeTypes) != operation.OwnerType ||
			len(operation.Operands) == 2 && fieldStoreOperandType(operation.Operands[1], v.storeTypes) != hir.TypeUSize {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "invalid pointer address conversion"})
		}
		provenanceDetail = "pointer conversion lacks matching unsafe provenance"
	case OperationPointerOffset, OperationPointerByteOffset, OperationPointerDistance:
		if !ValidPointerArithmetic(operation) || fieldStoreOperandType(operation.Operands[0], v.storeTypes) != operation.OwnerType ||
			fieldStoreOperandType(operation.Operands[1], v.storeTypes) != operation.IndexType {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "invalid raw pointer arithmetic"})
		}
		provenanceDetail = "pointer arithmetic lacks matching unsafe provenance"
	case OperationRawLoad, OperationRawStore:
		if !ValidRawAccessShape(operation) || fieldStoreOperandType(operation.Operands[0], v.storeTypes) != operation.OwnerType ||
			operation.Kind == OperationRawStore && fieldStoreOperandType(operation.Operands[1], v.storeTypes) != operation.Type {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "raw memory access has invalid pointer or value type"})
		}
		provenanceDetail = "raw memory access lacks matching unsafe provenance"
	case OperationRawAddress:
		element, mutable, pointer := hir.RawPointerElement(operation.Type)
		shapeValid := operation.DestinationLocal != NoLocal && len(operation.Operands) == 1 &&
			operation.Operands[0].Kind == OperandLocal && operation.OwnerType != hir.ParseType("") && operation.OwnerType != hir.TypeInvalid &&
			pointer && (element == operation.OwnerType || element == hir.TypeVoid) &&
			(operation.Operator == "&" && !mutable || operation.Operator == "&mut")
		if !shapeValid {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "raw address shape is invalid"})
		}
		provenanceDetail = "raw address lacks matching unsafe provenance"
	case OperationRawBorrowPointer:
		sourceElement, sourceMutable, sourceBorrow := hir.BorrowElement(operation.OwnerType)
		targetElement, targetMutable, targetPointer := hir.RawPointerElement(operation.Type)
		shapeValid := operation.DestinationLocal != NoLocal && len(operation.Operands) == 1 &&
			operation.Operands[0].Kind == OperandLocal && sourceBorrow && targetPointer &&
			(targetElement == sourceElement || targetElement == hir.TypeVoid) &&
			(sourceMutable || !targetMutable) && operation.Operator == "as"
		if !shapeValid {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "raw borrow pointer shape is invalid"})
		}
		provenanceDetail = "raw borrow pointer lacks matching unsafe provenance"
	case OperationStrFromRawParts, OperationCStrFromRawParts, OperationByteSliceFromRawParts, OperationMutByteSliceFromRawParts:
		_, ownerMutable, ownerBorrow := hir.BorrowElement(operation.OwnerType)
		wantType := hir.SharedBorrow(hir.TypeStr)
		wantOperator := "str::from_raw_parts"

		wantOwnerMutable := false
		if operation.Kind == OperationCStrFromRawParts {
			wantType = hir.SharedBorrow(hir.TypeCStr)
			wantOperator = "CStr::from_raw_parts"

		} else if operation.Kind == OperationByteSliceFromRawParts {
			wantType = hir.SharedBorrow(hir.TypeByteSlice)
			wantOperator = "byte_slice::from_raw_parts"

		} else if operation.Kind == OperationMutByteSliceFromRawParts {
			wantType = hir.MutableBorrow(hir.TypeByteSlice)
			wantOperator = "byte_slice::from_raw_parts_mut"

			wantOwnerMutable = true
		}
		shapeValid := operation.DestinationLocal != NoLocal && len(operation.Operands) == 3 &&
			operation.Operands[0].Kind == OperandLocal && ownerBorrow && ownerMutable == wantOwnerMutable &&
			operation.Type == wantType && operation.Operator == wantOperator
		if !shapeValid {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "borrowed-view raw-parts shape is invalid"})
		}
		provenanceDetail = "borrowed-view raw-parts construction lacks matching unsafe provenance"
	case OperationStrDataAddress:
		element, mutable, pointer := hir.RawPointerElement(operation.Type)
		shapeValid := operation.DestinationLocal != NoLocal && len(operation.Operands) == 1 &&
			(operation.Operands[0].Kind == OperandString || operation.Operands[0].Kind == OperandLocal) &&
			operation.OwnerType == hir.SharedBorrow(hir.TypeStr) &&
			pointer && element == hir.TypeU8 && !mutable && operation.Operator == "as"
		if !shapeValid {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "string data address shape is invalid"})
		}
		provenanceDetail = "string data address lacks matching unsafe provenance"
	case OperationByteSliceDataAddress:
		element, mutable, pointer := hir.RawPointerElement(operation.Type)
		ownerElement, ownerMutable, ownerBorrow := hir.BorrowElement(operation.OwnerType)
		staticStorageValid := len(operation.Operands) == 1 &&
			(operation.Operands[0].Kind != OperandByteString || !ownerMutable)
		shapeValid := operation.DestinationLocal != NoLocal && len(operation.Operands) == 1 &&
			(operation.Operands[0].Kind == OperandByteString || operation.Operands[0].Kind == OperandLocal) &&
			ownerBorrow && ownerElement == hir.TypeByteSlice && staticStorageValid &&
			pointer && element == hir.TypeU8 && (ownerMutable || !mutable) && operation.Operator == "as"
		if !shapeValid {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "byte-slice data address shape is invalid"})
		}
		provenanceDetail = "byte-slice data address lacks matching unsafe provenance"
	case OperationCStrDataAddress:
		element, mutable, pointer := hir.RawPointerElement(operation.Type)
		shapeValid := operation.DestinationLocal != NoLocal && len(operation.Operands) == 1 &&
			(operation.Operands[0].Kind == OperandCString || operation.Operands[0].Kind == OperandLocal) &&
			operation.OwnerType == hir.SharedBorrow(hir.TypeCStr) &&
			pointer && element == hir.TypeU8 && !mutable && operation.Operator == "as"
		if !shapeValid {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "C string data address shape is invalid"})
		}
		provenanceDetail = "C string data address lacks matching unsafe provenance"
	default:
		return nil
	}

	provenance, found := v.unsafeByEntity[operation.Entity]
	scope := operation.UnsafeScope
	contains := sameSpanSource(scope, operation.Span) &&
		scope.StartByte <= operation.Span.StartByte && scope.EndByte >= operation.Span.EndByte
	if operation.Entity != sourceEntity(operation.Kind.String(), operation.Span) || !contains || !found ||
		provenance.SourceSpanEntity != sourceEntity("span", operation.Span) ||
		provenance.ScopeEntity != sourceEntity("unsafe-scope", scope) {
		failures = appendVerificationErrors(failures, VerificationError{Code: "V1701", Entity: entity, Detail: provenanceDetail})
	}
	if operation.DestinationLocal != NoLocal {
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	}
	return failures
}
