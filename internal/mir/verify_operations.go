package mir

import (
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
)

// operationVerifier holds the definition context for one function. Worklist state
// is passed separately; operation checks update its existing maps in evaluation order.
type operationVerifier struct {
	function         *Function
	functions        map[hir.SymbolID]*Function
	structTypes      map[hir.Type]*StructType
	enumTypes        map[hir.Type]*EnumType
	resourceTypes    map[hir.Type]*ResourceType
	payloadOwnership map[hir.Type]bool
	resources        map[hir.SymbolID]ResourceLocal
	dropEffects      map[hir.Type][]hir.Effect
	flags            map[string]DropFlag
	unsafeByEntity   map[string]UnsafeOperation
	storeTypes       map[LocalID]hir.Type
	fields           *aggregateFieldIndex
}

func (v *operationVerifier) verifyOperation(state verificationState, operation Operation, entity string) []VerificationError {
	function := v.function
	structTypes := v.structTypes
	enumTypes := v.enumTypes
	resourceTypes := v.resourceTypes
	resources := v.resources
	dropEffects := v.dropEffects
	flags := v.flags
	storeTypes := v.storeTypes
	var failures []VerificationError
	if !operation.Kind.Valid() {
		failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationKind, Entity: entity, Detail: fmt.Sprintf("unknown MIR operation kind %q", operation.Kind)})
		return failures
	}
	if detail := verifyIndexedViewOperands(operation, storeTypes); detail != "" {
		failures = appendVerificationErrors(failures, VerificationError{Code: CodeStorageOperands, Entity: entity, Detail: detail})
	}
	for _, operand := range operation.Operands {
		if verificationReportsFull(failures) {
			return failures
		}
		if operand.Kind == OperandRegion || fieldStoreOperandType(operand, storeTypes) == hir.TypeRegion {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1403", Entity: entity, Detail: "Region capability is only an internal call argument"})
		}
	}
	if operation.Parallel != nil && !IsAtomicJob(operation) {
		failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "invalid parallel operation"})
	}
	if operation.SourceForm != "" {
		failures = appendVerificationErrors(failures, VerificationError{Code: "V1601", Entity: entity, Detail: "source-only form remains: " + operation.SourceForm})
	}
	if operation.MovePayload && operation.Kind != OperationResultPayload && operation.Kind != OperationOptionPayload {
		failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "payload move is attached to a non-payload operation"})
	}
	failures = appendVerificationErrors(failures, v.verifyOwningPayload(operation, entity)...)
	switch operation.Kind {
	case OperationClosureCreate:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if detail := verifyClosureConstruction(operation, v.functions, storeTypes); detail != "" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: detail})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationCCallback:
		if operation.DestinationLocal < 0 || operation.Symbol == hir.NoSymbol || !hir.IsCCallback(operation.Type) || len(operation.Operands) != 0 || operation.Variant != "" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "invalid bounded callback construction"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationInitialize:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if len(operation.Operands) > 1 || len(operation.Operands) == 1 && operation.DestinationLocal != LocalID(operation.Symbol) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "resource initialization shape is invalid"})
		}
		if state.live[operation.Symbol] {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1002", Entity: entity, Detail: "resource initialized twice"})
		}
		state.live[operation.Symbol] = true
	case OperationUse:
		if !state.live[operation.Symbol] {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1002", Entity: entity, Detail: "value used before initialization"})
		}
	case OperationMove:
		if operation.ProjectionEntity != "" {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1103", Entity: operation.ProjectionEntity, Detail: "resource move names a projected place"})
		}
		if resource, found := resources[operation.Symbol]; found && !state.live[operation.Symbol] {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1101", Entity: resourceEntity(resource, entity), Detail: "resource moved after discharge"})
		}
		state.live[operation.Symbol] = false
	case OperationDropFlagInit:
		flag := state.flags[operation.DropFlagEntity]
		flag.initialized = true
		flag.active = true
		state.flags[operation.DropFlagEntity] = flag
	case OperationDropFlagClear:
		flag := state.flags[operation.DropFlagEntity]
		if _, declared := flags[operation.DropFlagEntity]; !declared || !flag.initialized {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1201", Entity: operation.DropFlagEntity, Detail: "drop flag used before initialization"})
		}
		flag.active = false
		state.flags[operation.DropFlagEntity] = flag
	case OperationDrop:
		resource, found := resources[operation.Symbol]
		if found {
			required, known := dropEffects[resource.Type]
			if !known {
				required = resourceCleanupEffects(resource.Type, resourceTypes)
				dropEffects[resource.Type] = required
			}
			missing := hir.MissingEffects(function.Effects, required)
			if function.Execution == "private" {
				missing = slices.DeleteFunc(missing, hir.ExecutionEffect)
			}
			if len(missing) != 0 {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeEffectAuthority, Entity: entity, Detail: "resource cleanup exceeds function effect authority"})
			}
		}
		if found && !state.live[operation.Symbol] {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1101", Entity: resourceEntity(resource, entity), Detail: "resource dropped after discharge"})
		}
		if operation.DropFlagEntity != "" {
			if state.flags[operation.DropFlagEntity].active {
				failures = appendVerificationErrors(failures, VerificationError{Code: "V1202", Entity: entity, Detail: "drop runs before its active flag is cleared"})
			}
		} else if !operation.FlagClearedFirst {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1202", Entity: entity, Detail: "drop does not clear its active flag first"})
		}
		state.live[operation.Symbol] = false
	case OperationBurn:
		resource, found := resources[operation.Symbol]
		if !found || operation.Type == hir.ParseType("") || operation.Type == hir.TypeInvalid || found && operation.Type != resource.Type ||
			operation.ProjectionEntity != "" || operation.Destination != "" || operation.DestinationLocal != NoLocal ||
			len(operation.Operands) != 0 || operation.DropFlagEntity != "" || operation.FlagClearedFirst {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1104", Entity: entity, Detail: "burn does not name one direct declared resource root"})
		}
		if found && !state.live[operation.Symbol] {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1101", Entity: resourceEntity(resource, entity), Detail: "resource burned after discharge"})
		}
		state.live[operation.Symbol] = false
	case OperationCheckedDivision:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		categories, valid := divisionTrapCategories(operation.OwnerType)
		if !validCheckedDivisionShape(operation) || !valid || !slices.Equal(operation.TrapCategories, categories) {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1501", Entity: entity, Detail: "division is missing required trap checks"})
		}
	case OperationArithmeticCheck:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		_, categories, valid := checkedArithmeticSpec(operation.Operator, len(operation.Operands))
		if !valid || !validCheckedArithmeticShape(operation) || !slices.Equal(operation.TrapCategories, categories) {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1501", Entity: entity, Detail: "arithmetic operation is missing required trap checks"})
		}
	case OperationViewIndexCheck:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validViewIndexShape(operation, false) || !slices.Equal(operation.TrapCategories, []string{"bounds"}) {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1501", Entity: entity, Detail: "byte-view index is missing its bounds check"})
		}
	case OperationViewSliceCheck:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validViewSliceShape(operation, false) || !slices.Equal(operation.TrapCategories, []string{"bounds"}) ||
			hir.MutableIndexedView(operation.OwnerType) && fieldStoreOperandType(operation.Operands[0], storeTypes) != operation.OwnerType {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1501", Entity: entity, Detail: "immutable byte-view slice is missing its bounds check"})
		}
	case OperationAssign:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationUnary:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validUnaryShape(operation) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "typed scalar unary operation shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationBinary:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validBinaryShape(operation) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "typed scalar binary operation shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationSharedReborrow:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !ValidSharedReborrowShape(operation) || fieldStoreOperandType(operation.Operands[0], storeTypes) != operation.OwnerType {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "shared reborrow must shorten the same exclusive referent"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationScalarCast:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if operation.DestinationLocal == NoLocal || len(operation.Operands) != 1 || operation.Operator != "as" ||
			!hir.ScalarCast(operation.OwnerType, operation.Type) ||
			hir.F32Cast(operation.OwnerType, operation.Type) && fieldStoreOperandType(operation.Operands[0], storeTypes) != operation.OwnerType ||
			!scalarCastOperandMatches(operation.Operands[0], operation.OwnerType) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "scalar cast shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationArrayConstruct:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validArrayConstructShape(operation) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "fixed-array construction shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationArrayBorrowView:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validArrayBorrowViewShape(operation) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "fixed-array byte-view borrow shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationArrayLength:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validArrayLengthShape(operation) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "fixed-array length shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationStorageLayout:
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationStorageTake, OperationStorageBorrow, OperationStorageBorrowMut:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if (operation.Kind == OperationStorageBorrow || operation.Kind == OperationStorageBorrowMut) && isIndexedStorageView(operation.Type) &&
			(len(operation.Operands) != 3 || fieldStoreOperandType(operation.Operands[0], storeTypes) != operation.OwnerType ||
				fieldStoreOperandType(operation.Operands[1], storeTypes) != operation.IndexType ||
				fieldStoreOperandType(operation.Operands[2], storeTypes) != hir.TypeUSize) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeStorageOperands, Entity: entity, Detail: "private storage view operand types are invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationStorageElementAddress:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if len(operation.Operands) != 2 ||
			fieldStoreOperandType(operation.Operands[0], storeTypes) != hir.RawPointer(hir.TypeVoid, true) ||
			fieldStoreOperandType(operation.Operands[1], storeTypes) != hir.TypeUSize {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeStorageOperands, Entity: entity, Detail: "private storage element address operand types are invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationStoragePut:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if len(operation.Operands) == 2 && operation.Operands[1].Kind == OperandLocal {
			state.live[hir.SymbolID(operation.Operands[1].Local)] = false
		}
	case OperationArrayIndexCheck:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validArrayIndexShape(operation, false) || !slices.Equal(operation.TrapCategories, []string{"bounds"}) {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1501", Entity: entity, Detail: "fixed-array index is missing its bounds check"})
		}
	case OperationArrayIndex:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validArrayIndexShape(operation, true) || len(operation.TrapCategories) != 0 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "fixed-array index shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationArrayIndexStore:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validArrayIndexStoreShape(operation) || len(operation.TrapCategories) != 0 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "fixed-array index store shape is invalid"})
		}
	case OperationResultConstruct:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if len(operation.Operands) != 1 || operation.DestinationLocal == NoLocal {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "Result operation must have one operand and one destination"})
		}
		if operation.Variant != "ok" && operation.Variant != "err" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "Result operation has an invalid variant"})
		}
		if _, _, ok := hir.ResultElements(operation.Type); !ok {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationType, Entity: entity, Detail: "Result construction has no concrete Result type"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationResultPayload:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if len(operation.Operands) != 1 || operation.DestinationLocal == NoLocal {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "Result operation must have one operand and one destination"})
		}
		if operation.Variant != "ok" && operation.Variant != "err" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "Result operation has an invalid variant"})
		}
		if operation.Type == hir.TypeInvalid || operation.Type == hir.ParseType("") {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationType, Entity: entity, Detail: "Result payload has no concrete payload type"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationOptionConstruct:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		validShape := operation.DestinationLocal != NoLocal &&
			(operation.Variant == "some" && len(operation.Operands) == 1 || operation.Variant == "none" && len(operation.Operands) == 0)
		if !validShape {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "Option construction shape does not match its variant"})
		}
		if _, ok := hir.OptionElement(operation.Type); !ok {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationType, Entity: entity, Detail: "Option construction has no concrete Option type"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationOptionPayload:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if operation.DestinationLocal == NoLocal || operation.Variant != "some" || len(operation.Operands) != 1 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "Option payload extraction must target Some"})
		}
		if operation.Type == hir.TypeInvalid || operation.Type == hir.ParseType("") {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationType, Entity: entity, Detail: "Option payload has no concrete payload type"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationEnumConstruct:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		definition := enumTypes[operation.Type]
		variant, found := enumVariantDefinition(definition, operation.Variant)
		if definition == nil || !found {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: enumTypeEntity(operation.Type), Detail: "enum construction type or variant has no definition"})
		}
		if operation.DestinationLocal == NoLocal || len(operation.Fields) != len(operation.Operands) || !sameNames(operation.Fields, enumFieldNames(variant.Fields)) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "enum construction fields do not match the variant definition"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationEnumPayload:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		definition := enumTypes[operation.OwnerType]
		variant, variantFound := enumVariantDefinition(definition, operation.Variant)
		field, fieldFound := enumFieldDefinition(variant, operation.Field)
		if definition == nil || !variantFound || !fieldFound || field.Type != operation.Type || operation.DestinationLocal == NoLocal || len(operation.Operands) != 1 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "enum payload extraction does not match the variant definition"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationRawAddress, OperationRawLoad, OperationPointerOffset, OperationPointerByteOffset, OperationPointerDistance,
		OperationPointerToAddress, OperationAddressToPointer, OperationAssembly, OperationMemory, OperationPointerCast, OperationPointerWithAddress, OperationRawStore, OperationRawBorrowPointer, OperationStrFromRawParts, OperationCStrFromRawParts, OperationByteSliceFromRawParts, OperationMutByteSliceFromRawParts, OperationStrDataAddress, OperationByteSliceDataAddress, OperationCStrDataAddress:
		failures = appendVerificationErrors(failures, v.verifyPointerOperation(state, operation, entity)...)
	case OperationStructConstruct:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		definition := structTypes[operation.Type]
		if definition == nil {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: structTypeEntity(operation.Type), Detail: "struct construction type has no definition"})
		}
		if operation.DestinationLocal == NoLocal || operation.Type == hir.ParseType("") || operation.Type == hir.TypeInvalid || len(operation.Fields) != len(operation.Operands) || !uniqueNonEmpty(operation.Fields) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "struct construction shape is invalid"})
		}
		if definition != nil && !slices.Equal(operation.Fields, structFieldNames(definition.Fields)) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "struct construction fields do not match the definition"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationResourceConstruct:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		definition := resourceTypes[operation.Type]
		if definition == nil {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: resourceTypeEntity(operation.Type), Detail: "resource construction type has no definition"})
		}
		if operation.DestinationLocal == NoLocal || operation.Type == hir.ParseType("") || operation.Type == hir.TypeInvalid || len(operation.Fields) != len(operation.Operands) || !uniqueNonEmpty(operation.Fields) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "resource construction shape is invalid"})
		}
		if definition != nil && !slices.Equal(operation.Fields, resourceFieldNames(definition.Fields)) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "resource construction fields do not match the definition"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationFieldStore:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		valid := ValidFieldStoreShape(operation) ||
			ValidCEnumArrayFieldStoreShape(operation, func(typ hir.Type) *StructType { return structTypes[typ] }, func(typ hir.Type) *EnumType { return enumTypes[typ] }) ||
			ValidCRecordArrayFieldStoreShape(operation, func(typ hir.Type) *StructType { return structTypes[typ] }, func(typ hir.Type) *EnumType { return enumTypes[typ] }) ||
			ValidCEnumFieldStoreShape(operation, enumTypes[operation.Type]) ||
			ValidOneWordStructFieldStoreShape(operation, structTypes[operation.Type]) ||
			ValidPlainStructFieldStoreShape(operation, func(typ hir.Type) *StructType { return structTypes[typ] })
		if valid {
			valid = fieldStoreOperandType(operation.Operands[0], storeTypes) == operation.OwnerType &&
				fieldStoreOperandType(operation.Operands[1], storeTypes) == operation.Type
		}
		aggregate := fieldAggregateType(operation.OwnerType)
		if len(operation.Fields) > 0 {
			_, found := ResolveNestedFieldStore(operation, func(typ hir.Type) *StructType { return structTypes[typ] })
			valid = valid && found
		} else if definition := structTypes[aggregate]; definition != nil {
			declared, found := v.fields.structField(definition, operation.Field)
			valid = valid && found && declared == operation.Type
		} else if definition := resourceTypes[aggregate]; definition != nil {
			declared, found := v.fields.resourceField(definition, operation.Field)
			valid = valid && found && declared == operation.Type
		} else {
			valid = false
		}
		if !valid {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "scalar field store does not match its writable owner and declared field"})
		}
	case OperationDerefStore:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if (!ValidDerefStoreShape(operation) && !ValidPlainStructDerefStoreShape(operation, func(typ hir.Type) *StructType { return structTypes[typ] })) ||
			fieldStoreOperandType(operation.Operands[0], storeTypes) != operation.OwnerType ||
			fieldStoreOperandType(operation.Operands[1], storeTypes) != operation.Type {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "dereference store does not match its mutable reference and admitted value"})
		}
	case OperationFieldRead, OperationFieldBorrow:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		fieldType := operation.Type
		if operation.Kind == OperationFieldBorrow {
			element, _, _ := hir.BorrowElement(operation.Type)
			if owner := structTypes[fieldAggregateType(operation.OwnerType)]; owner != nil && owner.Packed || !validFieldBorrowShape(operation) ||
				!validMutableFieldBorrow(operation, func(typ hir.Type) *StructType { return structTypes[typ] }) ||
				fieldStoreOperandType(operation.Operands[0], storeTypes) != operation.OwnerType {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "field borrow requires matching reference kinds, actual owner type and an admitted field"})
			}
			fieldType = element
		}
		aggregateType := fieldAggregateType(operation.OwnerType)
		resourceDefinition := resourceTypes[aggregateType]
		structDefinition := structTypes[aggregateType]
		if resourceDefinition == nil && structDefinition == nil {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: structTypeEntity(aggregateType), Detail: "field-read owner type has no aggregate definition"})
		}
		if operation.DestinationLocal == NoLocal || operation.OwnerType == hir.ParseType("") || operation.OwnerType == hir.TypeInvalid || operation.Type == hir.ParseType("") || operation.Type == hir.TypeInvalid || operation.Field == "" || len(operation.Operands) != 1 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "field read shape is invalid"})
		}
		if resourceDefinition != nil {
			declared, found := v.fields.resourceField(resourceDefinition, operation.Field)
			if !found || declared != fieldType {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "field read does not match the resource definition"})
			}
		}
		if structDefinition != nil {
			declared, found := v.fields.structField(structDefinition, operation.Field)
			if !found || declared != fieldType {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: entity, Detail: "field read does not match the struct definition"})
			}
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationViewLength:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		ownerElement, _, ownerBorrow := hir.BorrowElement(operation.OwnerType)
		ownerValid := ownerBorrow && (ownerElement == hir.TypeStr || ownerElement == hir.TypeByteSlice || hir.NonByteIndexedView(operation.OwnerType))
		operandValid := len(operation.Operands) == 1 && (operation.Operands[0].Kind == OperandLocal ||
			ownerElement == hir.TypeStr && operation.Operands[0].Kind == OperandString ||
			ownerElement == hir.TypeByteSlice && operation.Operands[0].Kind == OperandByteString)
		if operation.DestinationLocal == NoLocal || !ownerValid || !operandValid ||
			operation.Type != hir.TypeUSize || operation.Field != "len" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "borrowed-view length shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationViewEmpty:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		ownerElement, _, ownerBorrow := hir.BorrowElement(operation.OwnerType)
		ownerValid := ownerBorrow && (ownerElement == hir.TypeStr || ownerElement == hir.TypeByteSlice || hir.NonByteIndexedView(operation.OwnerType))
		operandValid := len(operation.Operands) == 1 && (operation.Operands[0].Kind == OperandLocal ||
			ownerElement == hir.TypeStr && operation.Operands[0].Kind == OperandString ||
			ownerElement == hir.TypeByteSlice && operation.Operands[0].Kind == OperandByteString)
		if operation.DestinationLocal == NoLocal || !ownerValid || !operandValid ||
			operation.Type != hir.TypeBool || operation.Field != "is_empty" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "borrowed-view emptiness shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationViewIndex:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validViewIndexShape(operation, true) || len(operation.TrapCategories) != 0 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "byte-view index shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationViewElementBorrow:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !ValidViewElementBorrowShape(operation) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "indexed element borrow shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationViewIndexStore:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validViewIndexStoreShape(operation) || len(operation.TrapCategories) != 0 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "mutable byte-view index store shape is invalid"})
		}
	case OperationViewSlice:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if !validViewSliceShape(operation, true) || len(operation.TrapCategories) != 0 ||
			hir.MutableIndexedView(operation.OwnerType) && fieldStoreOperandType(operation.Operands[0], storeTypes) != operation.OwnerType {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "immutable byte-view slice shape is invalid"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationRegionEnter:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		arenaType, mutable, borrow := hir.BorrowElement(operation.Type)
		shapeValid := operation.Symbol != hir.NoSymbol && len(operation.Operands) == 1 &&
			operation.Operands[0].Kind == OperandLocal && operation.DestinationLocal == NoLocal &&
			borrow && mutable && operation.Operator == "&mut" && operation.OwnerType == arenaType &&
			resourceTypes[arenaType] != nil
		if !shapeValid {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1403", Entity: entity, Detail: "region enter shape is invalid"})
		}
		if operation.Symbol == hir.NoSymbol {
			break
		}
		if _, active := state.regions[operation.Symbol]; active {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1403", Entity: entity, Detail: "region is entered while already active"})
		} else {
			state.regions[operation.Symbol] = entity
		}
	case OperationRegionPlace:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		successType, failureType, result := hir.ResultElements(operation.Type)
		placedType, mutable, borrow := hir.BorrowElement(successType)
		payloadValid := borrow && !mutable && placedType == operation.OwnerType && operation.Operator == ""
		if operation.Operator == "alloc_zeroed_bytes" {
			payloadValid = successType == hir.MutableBorrow(hir.TypeByteSlice) && operation.OwnerType == hir.TypeUSize &&
				len(operation.Operands) == 1 && fieldStoreOperandType(operation.Operands[0], storeTypes) == hir.TypeUSize
		}
		if operation.Operator == "copy_bytes" {
			payloadValid = successType == hir.MutableBorrow(hir.TypeByteSlice) && operation.OwnerType == hir.SharedBorrow(hir.TypeByteSlice) &&
				len(operation.Operands) == 1 && fieldStoreOperandType(operation.Operands[0], storeTypes) == operation.OwnerType
		}
		if operation.Operator != "" {
			errorRecord := structTypes[failureType]
			payloadValid = payloadValid && errorRecord != nil && len(errorRecord.Fields) == 1 && errorRecord.Fields[0].Type == hir.TypeU32
		}
		shapeValid := result && payloadValid &&
			failureType != hir.TypeInvalid && failureType != hir.ParseType("") && len(operation.Operands) == 1 &&
			operation.DestinationLocal != NoLocal && operation.OwnerType != hir.TypeInvalid && operation.OwnerType != hir.ParseType("")
		if _, active := state.regions[operation.Symbol]; !active || !shapeValid {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1403", Entity: entity, Detail: "region placement does not name one active region and value"})
		}
		state.live[hir.SymbolID(operation.DestinationLocal)] = true
	case OperationRegionReset:
		owner, active := state.regions[operation.Symbol]
		if !active || owner == "" || len(operation.Operands) != 0 || operation.DestinationLocal != NoLocal || !validRegionExitKind(operation.ExitKind) {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1403", Entity: entity, Detail: "region reset does not close one active region"})
		}
		if active && owner != "" {
			delete(state.regions, operation.Symbol)
		}
	case OperationResultSwitch:
		failures = appendVerificationErrors(failures, verifyOperands(state, operation.Operands, entity)...)
		if len(operation.Operands) != 1 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeOperationShape, Entity: entity, Detail: "Result switch operation must have one operand"})
		}
	}
	return failures
}
