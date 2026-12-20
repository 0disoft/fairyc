package mir

import (
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
)

func verifyAssertEdges(function *Function) []VerificationError {
	var blocks map[BlockID]*Block
	var failures []VerificationError
	for index := range function.Blocks {
		if verificationReportsFull(failures) {
			return failures
		}
		block := &function.Blocks[index]
		terminator := block.Terminator
		if terminator.Kind != TerminatorSwitch || terminator.SwitchKind != "assert" {
			continue
		}
		entity := terminatorEntity(block.ID, terminator)
		if len(terminator.Successors) != 2 || terminator.Successors[0] == terminator.Successors[1] {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1501", Entity: entity, Detail: "assertion is missing distinct success and failure edges"})
			continue
		}
		// Only assertions with two distinct edges need target lookup. Functions
		// without assertions, or with only malformed edge lists, need no index.
		if blocks == nil {
			blocks = make(map[BlockID]*Block, len(function.Blocks))
			for blockIndex := range function.Blocks {
				if verificationReportsFull(failures) {
					return failures
				}
				blocks[function.Blocks[blockIndex].ID] = &function.Blocks[blockIndex]
			}
		}
		trap := blocks[terminator.Successors[1]]
		if trap == nil || trap.Terminator.Kind != TerminatorTrap || !slices.Equal(trap.Terminator.TrapCategories, []string{"assertion-failed"}) {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1501", Entity: entity, Detail: "assertion failure edge does not trap as assertion-failed"})
		}
	}
	return failures
}

func verifyTrapCheckEdges(function *Function) []VerificationError {
	var blocks map[BlockID]*Block
	var dominators *blockDominatorSets
	var markers checkedMarkerIndex
	var failures []VerificationError
	for blockIndex := range function.Blocks {
		if verificationReportsFull(failures) {
			return failures
		}
		block := &function.Blocks[blockIndex]
		for operationIndex, operation := range block.Operations {
			if verificationReportsFull(failures) {
				return failures
			}
			switchKind, markerKind, categories, trapping := trappingOperationSpec(operation)
			if !trapping {
				continue
			}
			// Functions without trapping operations need no dominance analysis.
			// Build the graph once, on the first operation that consumes it.
			if dominators == nil {
				blocks, dominators = trapCheckGraph(function)
				if dominators == nil {
					return []VerificationError{{Code: "V1501", Entity: operationEntity(block.ID, operationIndex, operation),
						Detail: "checked-edge dominance analysis exceeds the 64 MiB verifier budget"}}
				}
				markers = indexCheckedMarkers(function)
			}
			entity := operationEntity(block.ID, operationIndex, operation)
			checkedOperator, checkedOperands := trappingCheckIdentity(operation)
			invalidMarker, complete := completeCheckedDominator(markers, blocks, dominators, block.ID, switchKind, markerKind, checkedOperator,
				checkedOperands, operation.OwnerType, operation.Type, categories)
			if !complete {
				failureEntity := entity
				detail := "trapping operation is not dominated by its complete checked edge"
				if invalidMarker != "" {
					failureEntity = invalidMarker
					detail = "trapping operation is missing its complete check marker"
				}
				failures = appendVerificationErrors(failures, VerificationError{Code: "V1501", Entity: failureEntity, Detail: detail})
			}
		}
	}
	return failures
}

func trapCheckGraph(function *Function) (map[BlockID]*Block, *blockDominatorSets) {
	blocks := make(map[BlockID]*Block, len(function.Blocks))
	predecessors := make(map[BlockID][]BlockID, len(function.Blocks))
	for index := range function.Blocks {
		block := &function.Blocks[index]
		blocks[block.ID] = block
		for _, successor := range block.Terminator.Successors {
			predecessors[successor] = append(predecessors[successor], block.ID)
		}
	}
	return blocks, blockDominators(function, predecessors)
}

func completeCheckedDominator(markers checkedMarkerIndex, blocks map[BlockID]*Block, dominators *blockDominatorSets, target BlockID,
	switchKind string, markerKind OperationKind, operator string, operands []Operand, ownerType, resultType hir.Type, categories []string) (string, bool) {
	invalidMarker := ""
	key, valid := markerKey(markerKind, operator, operands)
	if !valid {
		return "", false
	}
	for _, marker := range markers[key] {
		candidate := marker.block
		if candidate.ID == target {
			continue
		}
		if !dominators.contains(target, candidate.ID) {
			continue
		}
		markerEntity, markerValid := checkedMarkerStatus(marker, ownerType, resultType, categories)
		if markerEntity != "" && !markerValid && invalidMarker == "" {
			invalidMarker = markerEntity
		}
		if !markerValid || len(candidate.Terminator.Successors) != 2 {
			continue
		}
		success := candidate.Terminator.Successors[0]
		if !dominators.contains(target, success) {
			continue
		}
		if checkedTerminatorMatches(candidate.Terminator, success, switchKind, operator, operands, ownerType) &&
			checkedTrapSuccessorMatches(blocks, candidate.Terminator, categories) {
			return "", true
		}
	}
	return invalidMarker, false
}

func trappingOperationSpec(operation Operation) (string, OperationKind, []string, bool) {
	if operation.Kind == OperationArrayIndex {
		return "checked-array-index", OperationArrayIndexCheck, []string{"bounds"}, validArrayIndexShape(operation, true)
	}
	if operation.Kind == OperationArrayIndexStore {
		return "checked-array-index", OperationArrayIndexCheck, []string{"bounds"}, validArrayIndexStoreShape(operation)
	}
	if operation.Kind == OperationViewElementBorrow {
		return "checked-view-index", OperationViewIndexCheck, []string{"bounds"}, ValidViewElementBorrowShape(operation)
	}
	if operation.Kind == OperationViewIndex {
		return "checked-view-index", OperationViewIndexCheck, []string{"bounds"}, validViewIndexShape(operation, true)
	}
	if operation.Kind == OperationViewIndexStore {
		return "checked-view-index", OperationViewIndexCheck, []string{"bounds"}, validViewIndexStoreShape(operation)
	}
	if operation.Kind == OperationViewSlice {
		return "checked-view-slice", OperationViewSliceCheck, []string{"bounds"}, validViewSliceShape(operation, true)
	}
	if operation.Kind == OperationUnary {
		switchKind, categories, valid := checkedArithmeticSpec(operation.Operator, len(operation.Operands))
		return switchKind, OperationArithmeticCheck, categories, valid && signedIntegerType(operation.OwnerType) && operation.Type == operation.OwnerType
	}
	if operation.Kind != OperationBinary || operation.OwnerType == hir.TypeF32 {
		return "", OperationInvalid, nil, false
	}
	if operation.Operator == "/" || operation.Operator == "%" {
		categories, valid := divisionTrapCategories(operation.OwnerType)
		return "checked-division", OperationCheckedDivision, categories, valid && validBinaryShape(operation)
	}
	switchKind, categories, valid := checkedArithmeticSpec(operation.Operator, len(operation.Operands))
	return switchKind, OperationArithmeticCheck, categories, valid && validBinaryShape(operation)
}

func trappingCheckIdentity(operation Operation) (string, []Operand) {
	if operation.Kind == OperationArrayIndexStore || operation.Kind == OperationViewIndexStore {
		return "[]", operation.Operands[:2]
	}
	return operation.Operator, operation.Operands
}

func checkedTerminatorMatches(terminator Terminator, continuation BlockID, switchKind, operator string, operands []Operand, ownerType hir.Type) bool {
	if terminator.Kind != TerminatorSwitch || terminator.SwitchKind != switchKind || terminator.Operator != operator ||
		len(terminator.Successors) != 2 || terminator.Successors[0] != continuation || !slices.Equal(terminator.SwitchOperands, operands) {
		return false
	}
	if switchKind == "checked-unary" || switchKind == "checked-arithmetic" || switchKind == "checked-division" || switchKind == "checked-shift" {
		return terminator.SwitchType == ownerType
	}
	return true
}

func checkedMarkerStatus(marker checkedMarker, ownerType, resultType hir.Type, categories []string) (string, bool) {
	operation := marker.block.Operations[marker.operation]
	typeMatches := (operation.Kind != OperationArithmeticCheck && operation.Kind != OperationCheckedDivision) ||
		operation.OwnerType == ownerType && operation.Type == resultType
	return operationEntity(marker.block.ID, marker.operation, operation), typeMatches && slices.Equal(operation.TrapCategories, categories)
}

func checkedTrapSuccessorMatches(blocks map[BlockID]*Block, terminator Terminator, categories []string) bool {
	if len(terminator.Successors) != 2 {
		return false
	}
	trap := blocks[terminator.Successors[1]]
	return trap != nil && trap.Terminator.Kind == TerminatorTrap && slices.Equal(trap.Terminator.TrapCategories, categories)
}
