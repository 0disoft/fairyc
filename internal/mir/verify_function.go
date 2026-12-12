package mir

import (
	"context"
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
)

func verifyFunction(function *Function, structTypes map[hir.Type]*StructType, enumTypes map[hir.Type]*EnumType, resourceTypes map[hir.Type]*ResourceType, foreignFunctions map[hir.SymbolID]*ForeignFunction, functions map[hir.SymbolID]*Function) []VerificationError {
	return verifyFunctionContext(context.Background(), function, structTypes, enumTypes, resourceTypes, foreignFunctions, functions, make(map[hir.Type][]hir.Effect), &aggregateFieldIndex{})
}

func verifyFunctionContext(ctx context.Context, function *Function, structTypes map[hir.Type]*StructType, enumTypes map[hir.Type]*EnumType, resourceTypes map[hir.Type]*ResourceType, foreignFunctions map[hir.SymbolID]*ForeignFunction, functions map[hir.SymbolID]*Function, dropEffects map[hir.Type][]hir.Effect, fields *aggregateFieldIndex) []VerificationError {
	if detail := verifyClosureTarget(function); detail != "" {
		return []VerificationError{{Code: CodeFunctionIdentity, Entity: function.Name, Detail: detail}}
	}
	storeTypes, err := fieldStoreLocalTypes(function, functions, foreignFunctions)
	if err != nil {
		return []VerificationError{{Code: CodeOperationType, Entity: function.Name, Detail: err.Error()}}
	}
	if int(function.Entry) < 0 || int(function.Entry) >= len(function.Blocks) {
		return []VerificationError{{Code: CodeControlFlow, Entity: function.Name, Detail: "entry block is missing"}}
	}
	var failures []VerificationError
	resources := make(map[hir.SymbolID]ResourceLocal, len(function.Resources))
	initial := verificationState{
		live:    make(map[hir.SymbolID]bool, len(function.Resources)),
		flags:   make(map[string]flagState, len(function.DropFlags)),
		regions: make(map[hir.SymbolID]string),
	}
	for _, resource := range function.Resources {
		if verificationReportsFull(failures) {
			return failures
		}
		resources[resource.Symbol] = resource
		initial.live[resource.Symbol] = resource.Parameter
		if !containsDefinedResource(resource.Type, resourceTypes) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateUse, Entity: resourceTypeEntity(resource.Type), Detail: "resource local type has no definition"})
		}
	}
	for index, parameter := range function.Parameters {
		if verificationReportsFull(failures) {
			return failures
		}
		initial.live[hir.SymbolID(parameter)] = true
		if index < len(function.ParameterTypes) && function.ParameterTypes[index] == hir.TypeRegion {
			// Empty entity marks a caller-owned capability: active, but not ours to reset.
			initial.regions[hir.SymbolID(parameter)] = ""
		}
	}
	flags := make(map[string]DropFlag, len(function.DropFlags))
	for _, flag := range function.DropFlags {
		if verificationReportsFull(failures) {
			return failures
		}
		flags[flag.Entity] = flag
		initial.flags[flag.Entity] = flagState{}
	}
	unsafeByEntity := make(map[string]UnsafeOperation, len(function.UnsafeOperations))
	for _, operation := range function.UnsafeOperations {
		if verificationReportsFull(failures) {
			return failures
		}
		if operation.Entity == "" {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1701", Entity: function.Name, Detail: "unsafe instruction has no entity identity"})
			continue
		}
		if _, duplicate := unsafeByEntity[operation.Entity]; duplicate {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1701", Entity: operation.Entity, Detail: "unsafe instruction entity is duplicated"})
			continue
		}
		unsafeByEntity[operation.Entity] = operation
	}
	verifier := operationVerifier{
		function:       function,
		functions:      functions,
		structTypes:    structTypes,
		enumTypes:      enumTypes,
		resourceTypes:  resourceTypes,
		resources:      resources,
		dropEffects:    dropEffects,
		flags:          flags,
		unsafeByEntity: unsafeByEntity,
		storeTypes:     storeTypes,
		fields:         fields,
	}
	type pendingBlock struct {
		id    BlockID
		state verificationState
	}
	checkStorageReturns := isIndexedStorageView(function.ResultType) && hasIndexedStorageBorrow(function)
	joins := verificationJoinPoints(function)
	retention := verificationLocalRetention(function)
	remainingSnapshots := maxVerificationSnapshotEntries
	queue := []pendingBlock{{id: function.Entry, state: initial}}
	seen := make(map[BlockID]verificationState)
	for len(queue) > 0 {
		if verificationReportsFull(failures) {
			return failures
		}
		if ctx.Err() != nil {
			return nil
		}
		item := queue[0]
		queue = queue[1:]
		if previous, found := seen[item.id]; found {
			merged, changed, incompatible := mergeVerificationState(previous, item.state, resources)
			if incompatible {
				failures = appendVerificationErrors(failures, VerificationError{Code: "V1002", Entity: blockEntityFor(function, item.id), Detail: "incoming initialization states disagree"})
				continue
			}
			if !changed {
				continue
			}
			item.state = merged
		}
		if int(item.id) < 0 || int(item.id) >= len(function.Blocks) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeControlFlow, Entity: blockEntityFor(function, item.id), Detail: "successor block is missing"})
			continue
		}
		block := function.Blocks[item.id]
		// A single-predecessor block transfers its owned state along the chain.
		// Only joins (including loop entries) require an immutable snapshot.
		state := item.state
		if joins[item.id] {
			seen[item.id] = item.state
			var ok bool
			state, ok = cloneVerificationSnapshot(item.state, &remainingSnapshots)
			if !ok {
				return appendVerificationErrors(failures, VerificationError{Code: "V1002", Entity: function.Name, Detail: "initialization state exceeds verifier snapshot budget"})
			}
		}
		for operationIndex, operation := range block.Operations {
			if verificationReportsFull(failures) {
				return failures
			}
			failures = appendVerificationErrors(failures, verifier.verifyOperation(state, operation, operationEntity(item.id, operationIndex, operation))...)
		}
		if verificationReportsFull(failures) {
			return failures
		}

		terminator := block.Terminator
		if terminator.Kind == TerminatorClosureCall {
			entity := terminatorEntity(item.id, terminator)
			failures = appendVerificationErrors(failures, verifyOperands(state, terminator.Arguments, entity)...)
			if detail := verifyClosureInvocation(terminator, storeTypes); detail != "" {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeCallSignature, Entity: entity, Detail: detail})
			}
			state.live[hir.SymbolID(terminator.DestinationLocal)] = true
		}
		if terminator.Kind == "" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeControlFlow, Entity: blockEntityFor(function, item.id), Detail: "reachable block has no terminator"})
			continue
		}
		if terminator.Kind == TerminatorCall && terminator.UnwindSuccessor != NoBlock {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1502", Entity: terminatorEntity(item.id, terminator), Detail: "Stage 0 call has an unwind successor"})
		}
		if terminator.Kind == TerminatorCall {
			entity := terminatorEntity(item.id, terminator)
			failures = appendVerificationErrors(failures, verifyOperands(state, terminator.Arguments, entity)...)
			foreign := foreignFunctions[terminator.Callee]
			internal := functions[terminator.Callee]
			failures = appendVerificationErrors(failures, verifyRegionCall(state, terminator, internal, entity)...)
			if terminator.ForeignABI != "" {
				provenance, hasProvenance := unsafeByEntity[entity]
				callEntity := sourceEntity("call", terminator.Span)
				sourceSpanEntity := sourceEntity("span", terminator.Span)
				scopeEntity := sourceEntity("unsafe-scope", terminator.UnsafeScope)
				scopeContainsCall := sameSpanSource(terminator.UnsafeScope, terminator.Span) &&
					terminator.UnsafeScope.StartByte <= terminator.Span.StartByte && terminator.UnsafeScope.EndByte >= terminator.Span.EndByte
				if foreign == nil || terminator.ForeignABI != "C" || terminator.Entity != callEntity || !scopeContainsCall ||
					!hasProvenance || provenance.SourceSpanEntity != sourceSpanEntity || provenance.ScopeEntity != scopeEntity {
					failures = appendVerificationErrors(failures, VerificationError{Code: "V1701", Entity: entity, Detail: "foreign call lacks a matching declaration or unsafe provenance"})
				}
			} else if foreign != nil {
				failures = appendVerificationErrors(failures, VerificationError{Code: "V1701", Entity: entity, Detail: "foreign call is missing its ABI and unsafe provenance"})
			} else if internal == nil {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeCallSignature, Entity: entity, Detail: "internal call names a missing function"})
			} else {
				if len(terminator.Arguments) != len(internal.ParameterTypes) {
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeCallSignature, Entity: entity, Detail: "internal call argument count does not match the callee signature"})
				}
				if (internal.ResultType == hir.TypeVoid && terminator.DestinationLocal != NoLocal) ||
					(internal.ResultType != hir.TypeVoid && terminator.DestinationLocal == NoLocal) {
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeCallSignature, Entity: entity, Detail: "internal call destination does not match the callee result"})
				}
			}
			if terminator.DestinationLocal != NoLocal {
				state.live[hir.SymbolID(terminator.DestinationLocal)] = true
			}
		}
		if terminator.Kind == TerminatorSwitch {
			failures = appendVerificationErrors(failures, verifyOperands(state, terminator.SwitchOperands, terminatorEntity(item.id, terminator))...)
			if !validSwitchShape(terminator) {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeControlFlow, Entity: terminatorEntity(item.id, terminator), Detail: "switch shape does not match its kind"})
			}
			if terminator.SwitchKind == "enum" {
				definition := enumTypes[terminator.SwitchType]
				if definition == nil || !slices.Equal(terminator.SwitchVariants, enumVariantNames(definition.Variants)) {
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeControlFlow, Entity: terminatorEntity(item.id, terminator), Detail: "enum switch variants do not match the enum definition"})
				}
			}
		}
		if terminator.Kind == TerminatorReturn {
			if function.ResultType == hir.TypeRegion || terminator.ReturnValue.Kind == OperandRegion || fieldStoreOperandType(terminator.ReturnValue, storeTypes) == hir.TypeRegion {
				failures = appendVerificationErrors(failures, VerificationError{Code: "V1403", Entity: function.Name, Detail: "Region capability cannot be returned"})
			}
			if function.ResultType == hir.TypeVoid {
				if terminator.ReturnValue.Kind != OperandInvalid {
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeReturnShape, Entity: terminatorEntity(item.id, terminator), Detail: "void return carries a value"})
				}
			} else {
				failures = appendVerificationErrors(failures, verifyOperands(state, []Operand{terminator.ReturnValue}, terminatorEntity(item.id, terminator))...)
				if (function.ResultType == hir.TypeClosureI32 || fieldStoreOperandType(terminator.ReturnValue, storeTypes) == hir.TypeClosureI32) && fieldStoreOperandType(terminator.ReturnValue, storeTypes) != function.ResultType {
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeReturnShape, Entity: function.Name, Detail: "closure return does not match the declared result"})
				}
				// The opaque address cannot establish the private descriptor’s element type.
				if checkStorageReturns && fieldStoreOperandType(terminator.ReturnValue, storeTypes) != function.ResultType {
					const detail = "private storage view return disagrees with the callable result type"
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeStorageReturn, Entity: terminatorEntity(item.id, terminator), Detail: detail})
				}
			}
			var reportedResources map[hir.SymbolID]struct{}
			for _, resource := range function.Resources {
				if verificationReportsFull(failures) {
					return failures
				}
				symbol := resource.Symbol
				if !state.live[symbol] || resources[symbol] != resource {
					continue
				}
				if _, reported := reportedResources[symbol]; reported {
					continue
				}
				if reportedResources == nil {
					reportedResources = make(map[hir.SymbolID]struct{})
				}
				reportedResources[symbol] = struct{}{}
				failures = appendVerificationErrors(failures, VerificationError{Code: "V1102", Entity: blockEntityFor(function, item.id), Detail: "resource " + resourceEntity(resource, fmt.Sprintf("local:%d", symbol)) + " exits without cleanup"})
			}
			failures = appendVerificationErrors(failures, verifyRegionExits(state.regions)...)
			continue
		}
		if terminator.Kind == TerminatorTrap || terminator.Kind == TerminatorUnreachable {
			continue
		}
		retention.retire(state.live, terminator.Successors, resources)
		for index, successor := range terminator.Successors {
			if verificationReportsFull(failures) {
				return failures
			}
			outgoing := state
			if index+1 < len(terminator.Successors) {
				var ok bool
				outgoing, ok = cloneVerificationSnapshot(state, &remainingSnapshots)
				if !ok {
					return appendVerificationErrors(failures, VerificationError{Code: "V1002", Entity: function.Name, Detail: "initialization state exceeds verifier snapshot budget"})
				}
			}
			queue = append(queue, pendingBlock{id: successor, state: outgoing})
		}
	}
	failures = appendVerificationErrors(failures, verifyTrapCheckEdges(function)...)
	if verificationReportsFull(failures) {
		return failures
	}
	failures = appendVerificationErrors(failures, verifyAssertEdges(function)...)

	for _, loan := range function.Loans {
		if verificationReportsFull(failures) {
			return failures
		}
		if loan.OutlivesOrigin {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1301", Entity: loan.Entity, Detail: "safe borrow outlives its origin"})
		}
	}
	if len(function.ReturnOrigins) > 0 {
		returned := 0
		for _, origin := range function.ReturnOrigins {
			if verificationReportsFull(failures) {
				return failures
			}
			if origin.Returned {
				returned++
			}
		}
		if returned != 1 {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1302", Entity: fallbackEntity(function.ReturnEntity, "terminator:return"), Detail: "safe-borrow return does not have exactly one origin"})
		}
	}
	for _, value := range function.RegionValues {
		if verificationReportsFull(failures) {
			return failures
		}
		if value.Escapes {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1401", Entity: value.Entity, Detail: "region-derived value escapes its region"})
		}
		if value.NeedsDrop {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1402", Entity: value.OperationEntity, Detail: "plain region receives a NeedsDrop value"})
		}
	}
	for _, operation := range function.UnsafeOperations {
		if verificationReportsFull(failures) {
			return failures
		}
		if operation.SourceSpanEntity == "" || operation.ScopeEntity == "" {
			failures = appendVerificationErrors(failures, VerificationError{Code: "V1701", Entity: operation.Entity, Detail: "unsafe instruction lacks source provenance"})
		}
	}
	return failures
}
