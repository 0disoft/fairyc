package packageartifact

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/packagegraph"
)

const (
	BodySchema  = "fairyc.package-function-body/v4"
	BodyVersion = "fairyc-package-function-body/4"
)

const (
	bodyInternalCallPrefix = "fn:"
	bodyForeignCallPrefix  = "foreign:"
)

var (
	ErrBodyArtifactTooLarge = errors.New("stable function-body artifact exceeds the caller byte limit")
	ErrBodyArtifactEncoding = errors.New("stable function-body artifact is not canonically encoded")
)

// StableBodyArtifact is the first cross-process function-body format. Internal calls bind through
// FunctionID, while foreign calls bind through the sorted foreign declaration in ContextID.
type StableBodyArtifact struct {
	ID         FunctionID                `json:"id"`
	Package    packagegraph.CoordinateID `json:"package"`
	ContextID  ContextID                 `json:"contextId"`
	LocalCount uint64                    `json:"localCount"`
	BlockCount uint64                    `json:"blockCount"`
	Function   mir.Function              `json:"function"`
	Calls      []StableBodyCall          `json:"calls"`
}

// StableBodyCall replaces one call terminator's build-local Callee symbol.
type StableBodyCall struct {
	Block  uint64 `json:"block"`
	Target string `json:"target"`
}

type bodyEnvelope struct {
	Schema  string             `json:"schema"`
	Version string             `json:"version"`
	Body    StableBodyArtifact `json:"body"`
}

// DescribeStableLeafBody removes build-local numbering from one independently verified function
// record and binds the result to the exact stable type context. This narrow entry point still
// rejects calls when a caller only wants the independently executable leaf subset.
func DescribeStableLeafBody(record FunctionRecord, context ContextDescriptor, coordinates map[hir.PackageID]packagegraph.CoordinateID, maxBytes uint64) (StableBodyArtifact, error) {
	return describeStableBody(record, context, coordinates, nil, nil, false, maxBytes)
}

// DescribeStableBody projects one artifact-owned function, including stable internal and foreign
// call targets. The complete package artifact is verified before its bindings are trusted.
func DescribeStableBody(record FunctionRecord, artifact Artifact, maxBytes uint64) (StableBodyArtifact, error) {
	if err := Verify(artifact); err != nil {
		return StableBodyArtifact{}, fmt.Errorf("verify package artifact before stable body projection: %w", err)
	}
	found := false
	for _, candidate := range artifact.Functions {
		if candidate.ID == record.ID && reflect.DeepEqual(candidate, record) {
			found = true
			break
		}
	}
	if !found {
		return StableBodyArtifact{}, fmt.Errorf("stable body record is not owned by the package artifact")
	}
	foreign, err := contextForeignIndices(artifact.Context, artifact.StableContext, artifact.PackageCoordinates)
	if err != nil {
		return StableBodyArtifact{}, err
	}
	return describeStableBody(record, artifact.StableContext, artifact.PackageCoordinates, artifactBindings(artifact), foreign, true, maxBytes)
}

func describeStableBody(record FunctionRecord, context ContextDescriptor, coordinates map[hir.PackageID]packagegraph.CoordinateID, bindings map[hir.SymbolID]FunctionID, foreign map[hir.SymbolID]uint64, allowCalls bool, maxBytes uint64) (StableBodyArtifact, error) {
	projection := &bodyContext{descriptor: context, maxBytes: maxBytes}
	return describeStableBodyInContext(record, projection, coordinates, bindings, foreign, allowCalls)
}

func describeStableBodyInContext(record FunctionRecord, context *bodyContext, coordinates map[hir.PackageID]packagegraph.CoordinateID, bindings map[hir.SymbolID]FunctionID, foreign map[hir.SymbolID]uint64, allowCalls bool) (StableBodyArtifact, error) {
	if err := verifyBinding(record.ID, record.Descriptor, record.Body, coordinates); err != nil {
		return StableBodyArtifact{}, fmt.Errorf("verify function binding before stable body projection: %w", err)
	}
	contextID, err := context.contextID()
	if err != nil {
		return StableBodyArtifact{}, fmt.Errorf("compute stable body context id: %w", err)
	}
	function, shape, err := canonicalizeFunctionGraphIDs(record.Body)
	if err != nil {
		return StableBodyArtifact{}, err
	}
	calls := make([]StableBodyCall, 0)
	for blockIndex := range function.Blocks {
		for oi := range function.Blocks[blockIndex].Operations {
			op := &function.Blocks[blockIndex].Operations[oi]
			if op.Kind != mir.OperationCCallback && op.Kind != mir.OperationClosureCreate {
				continue
			}
			if !allowCalls {
				return StableBodyArtifact{}, fmt.Errorf("stable leaf body does not admit callbacks")
			}
			id, found := bindings[op.Symbol]
			if !found {
				return StableBodyArtifact{}, fmt.Errorf("callback target %d has no stable FunctionID", op.Symbol)
			}
			op.Symbol, op.Variant = hir.NoSymbol, id.String()
		}
		terminator := &function.Blocks[blockIndex].Terminator
		if terminator.Kind != mir.TerminatorCall {
			continue
		}
		if !allowCalls {
			return StableBodyArtifact{}, fmt.Errorf("stable leaf function-body projection does not admit calls")
		}
		target := ""
		if terminator.ForeignABI == "" {
			id, found := bindings[terminator.Callee]
			if !found {
				return StableBodyArtifact{}, fmt.Errorf("function %q call symbol %d has no stable FunctionID", record.Body.Name, terminator.Callee)
			}
			target = bodyInternalCallPrefix + id.String()
		} else {
			index, found := foreign[terminator.Callee]
			if !found {
				return StableBodyArtifact{}, fmt.Errorf("function %q foreign call symbol %d has no stable context entry", record.Body.Name, terminator.Callee)
			}
			target = bodyForeignCallPrefix + strconv.FormatUint(index, 10)
		}
		terminator.Callee = hir.NoSymbol
		calls = append(calls, StableBodyCall{Block: uint64(blockIndex), Target: target})
	}
	owner := record.Body.Span.Package
	function.Symbol = hir.NoSymbol
	function.Name = record.Descriptor.Name
	if err := mapFunctionTypes(&function, func(value hir.Type) (hir.Type, error) {
		stable, stableErr := stableType(value, coordinates)
		return hir.ParseType(stable), stableErr
	}); err != nil {
		return StableBodyArtifact{}, fmt.Errorf("stabilize function body types: %w", err)
	}
	if err := mapFunctionSpans(&function, func(span hir.Span) (hir.Span, error) {
		if emptySpan(span) {
			return hir.Span{}, nil
		}
		if span.Package != owner || span.Source == "" || span.StartByte < 0 || span.EndByte < span.StartByte {
			return hir.Span{}, fmt.Errorf("span %+v does not belong to function package %d", span, owner)
		}
		span.Package = hir.DefaultPackage
		return span, nil
	}); err != nil {
		return StableBodyArtifact{}, fmt.Errorf("stabilize function body spans: %w", err)
	}
	if err := mapFunctionEntities(&function, func(value string) (string, error) {
		return stabilizeSourceEntity(value, owner)
	}); err != nil {
		return StableBodyArtifact{}, fmt.Errorf("stabilize function body entities: %w", err)
	}
	body := StableBodyArtifact{
		ID: record.ID, Package: record.Descriptor.Package, ContextID: contextID,
		LocalCount: uint64(shape.LocalCount), BlockCount: uint64(shape.BlockCount), Function: function, Calls: calls,
	}
	if err := ValidateStableBody(body); err != nil {
		return StableBodyArtifact{}, err
	}
	return body, nil
}

// RebindStableLeafBody restores one decoded leaf body into fresh package, function-symbol, and local
// namespaces. The returned function must still enter mir.Verify in its caller-owned closed world.
func RebindStableLeafBody(body StableBodyArtifact, context ContextDescriptor, coordinates map[hir.PackageID]packagegraph.CoordinateID, functionSymbol hir.SymbolID, firstLocal mir.LocalID, maxBytes uint64) (mir.Function, error) {
	if len(body.Calls) != 0 {
		return mir.Function{}, fmt.Errorf("stable leaf function body contains calls")
	}
	return rebindStableBody(body, context, coordinates, map[FunctionID]hir.SymbolID{body.ID: functionSymbol}, nil, firstLocal, maxBytes)
}

// RebindStableBody checks the current process-local context against its stable descriptor, then
// restores every internal and foreign call through caller-supplied fresh function symbols.
func RebindStableBody(body StableBodyArtifact, context ContextDescriptor, processContext mir.Program, coordinates map[hir.PackageID]packagegraph.CoordinateID, functionSymbols map[FunctionID]hir.SymbolID, firstLocal mir.LocalID, maxBytes uint64) (mir.Function, error) {
	contextBindings, err := bindingsForStableContext(processContext, context, coordinates)
	if err != nil {
		return mir.Function{}, err
	}
	actualContext, err := DescribeContext(processContext, coordinates, contextBindings)
	if err != nil {
		return mir.Function{}, fmt.Errorf("describe process-local context before body rebind: %w", err)
	}
	if !reflect.DeepEqual(actualContext, context) {
		return mir.Function{}, fmt.Errorf("process-local type context does not match stable function body context")
	}
	localForeign, err := contextForeignIndices(processContext, context, coordinates)
	if err != nil {
		return mir.Function{}, err
	}
	foreignSymbols := make(map[uint64]hir.SymbolID, len(localForeign))
	for symbol, index := range localForeign {
		if _, duplicate := foreignSymbols[index]; duplicate {
			return mir.Function{}, fmt.Errorf("stable foreign context index %d maps to multiple local symbols", index)
		}
		foreignSymbols[index] = symbol
	}
	return rebindStableBody(body, context, coordinates, functionSymbols, foreignSymbols, firstLocal, maxBytes)
}

func rebindStableBody(body StableBodyArtifact, context ContextDescriptor, coordinates map[hir.PackageID]packagegraph.CoordinateID, functionSymbols map[FunctionID]hir.SymbolID, foreignSymbols map[uint64]hir.SymbolID, firstLocal mir.LocalID, maxBytes uint64) (mir.Function, error) {
	if err := ValidateStableBody(body); err != nil {
		return mir.Function{}, err
	}
	rebinding := &bodyContext{descriptor: context, maxBytes: maxBytes}
	return rebindValidatedStableBodyInContext(body, rebinding, coordinates, functionSymbols, foreignSymbols, firstLocal)
}

// rebindValidatedStableBodyInContext requires body validation in the current
// operation: standalone callers validate above, and batch callers validate the
// enclosing artifact first. Context and fresh-namespace checks still run here.
func rebindValidatedStableBodyInContext(body StableBodyArtifact, context *bodyContext, coordinates map[hir.PackageID]packagegraph.CoordinateID, functionSymbols map[FunctionID]hir.SymbolID, foreignSymbols map[uint64]hir.SymbolID, firstLocal mir.LocalID) (mir.Function, error) {
	contextID, err := context.contextID()
	if err != nil {
		return mir.Function{}, fmt.Errorf("compute rebound body context id: %w", err)
	}
	if contextID != body.ContextID {
		return mir.Function{}, fmt.Errorf("stable function body context does not match the requested type context")
	}
	functionSymbol, found := functionSymbols[body.ID]
	if !found || functionSymbol == hir.NoSymbol {
		return mir.Function{}, fmt.Errorf("stable function body requires a fresh function symbol")
	}
	resolvePackage := context.packages
	if resolvePackage == nil {
		// Standalone rebinding retains the scan path instead of constructing a
		// workspace-sized index for one body.
		resolvePackage = func(coordinate packagegraph.CoordinateID) (packageCoordinateBinding, bool) {
			return scanPackageCoordinate(coordinate, coordinates)
		}
	}
	owner, err := packageForCoordinateWithResolver(body.Package, resolvePackage)
	if err != nil {
		return mir.Function{}, err
	}
	shape, err := bodyShape(body)
	if err != nil {
		return mir.Function{}, err
	}
	function, err := rebindFunctionGraphIDs(body.Function, shape, firstLocal)
	if err != nil {
		return mir.Function{}, err
	}
	function.Symbol = functionSymbol
	function.Name = hir.QualifiedModulePath(owner, body.Function.Name)
	for bi := range function.Blocks {
		for oi := range function.Blocks[bi].Operations {
			op := &function.Blocks[bi].Operations[oi]
			if op.Kind != mir.OperationCCallback && op.Kind != mir.OperationClosureCreate {
				continue
			}
			id, err := ParseFunctionID(op.Variant)
			if err != nil {
				return mir.Function{}, err
			}
			symbol, found := functionSymbols[id]
			if !found || symbol == hir.NoSymbol {
				return mir.Function{}, fmt.Errorf("callback target %s is unresolved", id)
			}
			op.Symbol, op.Variant = symbol, ""
		}
	}
	for _, call := range body.Calls {
		terminator := &function.Blocks[call.Block].Terminator
		switch {
		case strings.HasPrefix(call.Target, bodyInternalCallPrefix):
			id, parseErr := ParseFunctionID(strings.TrimPrefix(call.Target, bodyInternalCallPrefix))
			if parseErr != nil {
				return mir.Function{}, parseErr
			}
			symbol, exists := functionSymbols[id]
			if !exists || symbol == hir.NoSymbol {
				return mir.Function{}, fmt.Errorf("stable internal call target %s is unresolved", id)
			}
			terminator.Callee = symbol
		case strings.HasPrefix(call.Target, bodyForeignCallPrefix):
			index, parseErr := parseForeignCallTarget(call.Target)
			if parseErr != nil {
				return mir.Function{}, parseErr
			}
			symbol, exists := foreignSymbols[index]
			if !exists || symbol == hir.NoSymbol {
				return mir.Function{}, fmt.Errorf("stable foreign call context index %d is unresolved", index)
			}
			terminator.Callee = symbol
		default:
			return mir.Function{}, fmt.Errorf("stable call target %q is invalid", call.Target)
		}
	}
	if err := mapFunctionTypes(&function, func(value hir.Type) (hir.Type, error) {
		return rebindStableTypeWithResolver(value.String(), resolvePackage)
	}); err != nil {
		return mir.Function{}, fmt.Errorf("rebind function body types: %w", err)
	}
	if err := mapFunctionSpans(&function, func(span hir.Span) (hir.Span, error) {
		if emptySpan(span) {
			return hir.Span{}, nil
		}
		span.Package = owner
		return span, nil
	}); err != nil {
		return mir.Function{}, fmt.Errorf("rebind function body spans: %w", err)
	}
	if err := mapFunctionEntities(&function, func(value string) (string, error) {
		return rebindSourceEntity(value, owner)
	}); err != nil {
		return mir.Function{}, fmt.Errorf("rebind function body entities: %w", err)
	}
	descriptor, err := DescribeFunction(function, coordinates)
	if err != nil {
		return mir.Function{}, err
	}
	computed, err := ComputeFunctionID(descriptor)
	if err != nil {
		return mir.Function{}, err
	}
	if computed != body.ID {
		return mir.Function{}, fmt.Errorf("rebound function identity does not match stable body id")
	}
	return function, nil
}

// EncodeStableBody returns canonical exact-version JSON under a mandatory caller limit.
func EncodeStableBody(body StableBodyArtifact, maxBytes uint64) ([]byte, error) {
	if maxBytes == 0 {
		return nil, fmt.Errorf("stable function-body artifact byte limit must be positive")
	}
	if err := ValidateStableBody(body); err != nil {
		return nil, err
	}
	schema, version := bodyFormat(body)
	envelope := bodyEnvelope{Schema: schema, Version: version, Body: body}
	tooLarge, err := stableJSONExceedsLimit(envelope, maxBytes)
	if err != nil {
		return nil, fmt.Errorf("encode stable function-body artifact: %w", err)
	}
	if tooLarge {
		if err := stableJSONOperationError([]StableBodyArtifact{body}); err != nil {
			return nil, fmt.Errorf("encode stable function-body artifact: %w", err)
		}
		return nil, ErrBodyArtifactTooLarge
	}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("encode stable function-body artifact: %w", err)
	}
	if uint64(len(encoded)) > maxBytes {
		return nil, ErrBodyArtifactTooLarge
	}
	return encoded, nil
}

// DecodeStableBody enforces one canonical JSON value, an exact schema/version, strict fields, and
// complete independent body validation before returning the artifact.
func DecodeStableBody(encoded []byte, maxBytes uint64) (StableBodyArtifact, error) {
	if maxBytes == 0 {
		return StableBodyArtifact{}, fmt.Errorf("stable function-body artifact byte limit must be positive")
	}
	if len(encoded) == 0 {
		return StableBodyArtifact{}, fmt.Errorf("stable function-body artifact is empty")
	}
	if uint64(len(encoded)) > maxBytes {
		return StableBodyArtifact{}, ErrBodyArtifactTooLarge
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	var envelope bodyEnvelope
	if err := decoder.Decode(&envelope); err != nil {
		return StableBodyArtifact{}, fmt.Errorf("decode stable function-body artifact: %w", err)
	}
	if hasTrailingJSON(encoded, decoder) {
		return StableBodyArtifact{}, fmt.Errorf("decode stable function-body artifact: trailing JSON value or invalid data")
	}
	schema, version := bodyFormat(envelope.Body)
	if envelope.Schema != schema || envelope.Version != version {
		return StableBodyArtifact{}, fmt.Errorf("stable function-body schema or version is incompatible")
	}
	if err := ValidateStableBody(envelope.Body); err != nil {
		return StableBodyArtifact{}, fmt.Errorf("verify decoded stable function-body artifact: %w", err)
	}
	canonical, err := EncodeStableBody(envelope.Body, maxBytes)
	if err != nil {
		return StableBodyArtifact{}, err
	}
	if !bytes.Equal(encoded, canonical) {
		return StableBodyArtifact{}, ErrBodyArtifactEncoding
	}
	return envelope.Body, nil
}

// ValidateStableBody checks every invariant available without a process-local type context.
func ValidateStableBody(body StableBodyArtifact) error {
	if err := validateStableClosureRecords(body.Function); err != nil {
		return err
	}
	if body.ID == (FunctionID{}) || body.Package == (packagegraph.CoordinateID{}) || body.ContextID == (ContextID{}) {
		return fmt.Errorf("stable function-body identity is incomplete")
	}
	if body.Function.Symbol != hir.NoSymbol || !validLogicalFunctionName(body.Function.Name) {
		return fmt.Errorf("stable function body retains a build-local function identity")
	}
	shape, err := bodyShape(body)
	if err != nil {
		return err
	}
	canonical, canonicalShape, err := canonicalizeFunctionGraphIDs(body.Function)
	if err != nil {
		return err
	}
	if canonicalShape != shape || !reflect.DeepEqual(canonical, body.Function) {
		return fmt.Errorf("stable function body graph is not canonical")
	}
	callIndex := 0
	for blockIndex, block := range body.Function.Blocks {
		for _, op := range block.Operations {
			if op.Kind != mir.OperationCCallback && op.Kind != mir.OperationClosureCreate {
				continue
			}
			if op.Symbol != hir.NoSymbol {
				return fmt.Errorf("stable callback retains a build-local target")
			}
			id, err := ParseFunctionID(op.Variant)
			if err != nil || id == (FunctionID{}) {
				return fmt.Errorf("invalid stable callback target")
			}
		}
		if block.Terminator.Kind != mir.TerminatorCall {
			continue
		}
		if block.Terminator.Callee != hir.NoSymbol {
			return fmt.Errorf("stable function body call retains a build-local callee symbol")
		}
		if callIndex >= len(body.Calls) || body.Calls[callIndex].Block != uint64(blockIndex) {
			return fmt.Errorf("stable function body call bindings do not match call terminators")
		}
		call := body.Calls[callIndex]
		switch {
		case strings.HasPrefix(call.Target, bodyInternalCallPrefix):
			if block.Terminator.ForeignABI != "" {
				return fmt.Errorf("stable internal call target has a foreign ABI")
			}
			id, err := ParseFunctionID(strings.TrimPrefix(call.Target, bodyInternalCallPrefix))
			if err != nil || id == (FunctionID{}) {
				return fmt.Errorf("stable internal call target is invalid")
			}
		case strings.HasPrefix(call.Target, bodyForeignCallPrefix):
			if block.Terminator.ForeignABI != "C" {
				return fmt.Errorf("stable foreign call target has an invalid ABI")
			}
			if _, err := parseForeignCallTarget(call.Target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("stable call target %q is invalid", call.Target)
		}
		callIndex++
	}
	if callIndex != len(body.Calls) {
		return fmt.Errorf("stable function body has an extra or unsorted call binding")
	}
	if err := mapFunctionTypes(&canonical, func(value hir.Type) (hir.Type, error) {
		if !validStableType(value.String()) {
			return hir.TypeInvalid, fmt.Errorf("invalid stable body type %q", value)
		}
		return value, nil
	}); err != nil {
		return err
	}
	if err := mapFunctionSpans(&canonical, func(span hir.Span) (hir.Span, error) {
		if span.Package != hir.DefaultPackage || span.StartByte < 0 || span.EndByte < span.StartByte {
			return hir.Span{}, fmt.Errorf("stable function body retains an invalid local span %+v", span)
		}
		return span, nil
	}); err != nil {
		return err
	}
	if err := mapFunctionEntities(&canonical, func(value string) (string, error) {
		if strings.Contains(value, "$p") {
			return "", fmt.Errorf("stable function body entity retains a build-local package prefix")
		}
		return value, nil
	}); err != nil {
		return err
	}
	descriptor := FunctionDescriptor{Package: body.Package, Name: body.Function.Name}
	for _, parameterType := range body.Function.ParameterTypes {
		descriptor.ParameterTypes = append(descriptor.ParameterTypes, parameterType.String())
	}
	descriptor.ResultType = body.Function.ResultType.String()
	for _, effect := range body.Function.Effects {
		descriptor.Effects = append(descriptor.Effects, string(effect))
	}
	descriptor.DropGlueFor = body.Function.DropGlueFor.String()
	computed, err := ComputeFunctionID(descriptor)
	if err != nil {
		return fmt.Errorf("verify stable body function descriptor: %w", err)
	}
	if computed != body.ID {
		return fmt.Errorf("stable function-body id does not match its signature")
	}
	return nil
}

func bodyShape(body StableBodyArtifact) (bodyGraphShape, error) {
	maxInt := uint64(^uint(0) >> 1)
	if body.LocalCount > maxInt || body.BlockCount == 0 || body.BlockCount > maxInt {
		return bodyGraphShape{}, fmt.Errorf("stable function-body graph counts exceed host limits")
	}
	return bodyGraphShape{LocalCount: int(body.LocalCount), BlockCount: int(body.BlockCount)}, nil
}

func parseForeignCallTarget(target string) (uint64, error) {
	text := strings.TrimPrefix(target, bodyForeignCallPrefix)
	if text == target || text == "" {
		return 0, fmt.Errorf("stable foreign call target %q is invalid", target)
	}
	index, err := strconv.ParseUint(text, 10, 64)
	if err != nil || strconv.FormatUint(index, 10) != text {
		return 0, fmt.Errorf("stable foreign call target %q is invalid", target)
	}
	return index, nil
}

func contextForeignIndices(processContext mir.Program, stable ContextDescriptor, coordinates map[hir.PackageID]packagegraph.CoordinateID) (map[hir.SymbolID]uint64, error) {
	result := make(map[hir.SymbolID]uint64, len(processContext.ForeignFunctions))
	for _, foreign := range processContext.ForeignFunctions {
		described, err := DescribeContext(mir.Program{ForeignFunctions: []mir.ForeignFunction{foreign}}, coordinates, nil)
		if err != nil {
			return nil, fmt.Errorf("describe foreign function %q for stable body: %w", foreign.Name, err)
		}
		if len(described.ForeignFunctions) != 1 {
			return nil, fmt.Errorf("foreign function %q did not produce one stable context entry", foreign.Name)
		}
		declaration := described.ForeignFunctions[0]
		// The validated context is sorted by package and logical name.
		index, found := slices.BinarySearchFunc(stable.ForeignFunctions, declaration, compareContextForeign)
		if !found || !reflect.DeepEqual(stable.ForeignFunctions[index], declaration) {
			return nil, fmt.Errorf("foreign function %q is absent from the stable type context", foreign.Name)
		}
		result[foreign.Symbol] = uint64(index)
	}
	return result, nil
}

func bindingsForStableContext(processContext mir.Program, stable ContextDescriptor, coordinates map[hir.PackageID]packagegraph.CoordinateID) (map[hir.SymbolID]FunctionID, error) {
	bindings := make(map[hir.SymbolID]FunctionID)
	var resourceIndices map[string]int
	for _, resource := range processContext.ResourceTypes {
		if resource.DropSymbol == hir.NoSymbol {
			continue
		}
		stableTypeName, err := stableType(resource.Type, coordinates)
		if err != nil {
			return nil, err
		}
		if resourceIndices == nil {
			resourceIndices = make(map[string]int, len(stable.Resources))
			for index, candidate := range stable.Resources {
				// The descriptor has not yet been validated here. Preserve the
				// scan's first match even for reordered or duplicate entries.
				if _, found := resourceIndices[candidate.Type]; !found {
					resourceIndices[candidate.Type] = index
				}
			}
		}
		index, found := resourceIndices[stableTypeName]
		if !found || stable.Resources[index].DropFunctionID == (FunctionID{}) {
			return nil, fmt.Errorf("resource %q has no stable drop-function binding", resource.Type)
		}
		bindings[resource.DropSymbol] = stable.Resources[index].DropFunctionID
	}
	return bindings, nil
}

// rebindStableContextFunctionSymbols rewrites only internal resource-drop links. Type and foreign
// declaration rebinding remain owned by the current process-local context supplied by the caller.
func rebindStableContextFunctionSymbols(processContext mir.Program, stable ContextDescriptor, coordinates map[hir.PackageID]packagegraph.CoordinateID, functionSymbols map[FunctionID]hir.SymbolID) (mir.Program, error) {
	bindings, err := bindingsForStableContext(processContext, stable, coordinates)
	if err != nil {
		return mir.Program{}, err
	}
	actual, err := DescribeContext(processContext, coordinates, bindings)
	if err != nil {
		return mir.Program{}, err
	}
	if !reflect.DeepEqual(actual, stable) {
		return mir.Program{}, fmt.Errorf("process-local type context does not match stable context before function-symbol rebind")
	}
	result := mir.Clone(processContext)
	for index := range result.ResourceTypes {
		resource := &result.ResourceTypes[index]
		if resource.DropSymbol == hir.NoSymbol {
			continue
		}
		id := bindings[resource.DropSymbol]
		symbol, found := functionSymbols[id]
		if !found || symbol == hir.NoSymbol {
			return mir.Program{}, fmt.Errorf("stable resource drop target %s is unresolved", id)
		}
		resource.DropSymbol = symbol
	}
	return result, nil
}

func mapFunctionTypes(function *mir.Function, transform func(hir.Type) (hir.Type, error)) error {
	// All callers transform types using fixed bindings. Keep the memo local to
	// this walk so another function/package conversion cannot reuse stale types.
	mappedTypes := make(map[hir.Type]hir.Type)
	return walkFunctionTypes(function, func(value *hir.Type) error {
		original := *value
		mapped, found := mappedTypes[original]
		if !found {
			var err error
			mapped, err = transform(original)
			if err != nil {
				return err
			}
			mappedTypes[original] = mapped
		}
		*value = mapped
		return nil
	})
}

// visitFunctionTypes observes the same type slots as rewriting, without exposing
// writable fields or cloning the function's control-flow graph.
func visitFunctionTypes(function *mir.Function, visit func(hir.Type) error) error {
	return walkFunctionTypes(function, func(value *hir.Type) error { return visit(*value) })
}

func walkFunctionTypes(function *mir.Function, visit func(*hir.Type) error) error {
	mapType := func(value *hir.Type) error {
		if *value == hir.ParseType("") {
			return nil
		}
		return visit(value)
	}
	for index := range function.ParameterTypes {
		if err := mapType(&function.ParameterTypes[index]); err != nil {
			return err
		}
	}
	if err := mapType(&function.ResultType); err != nil {
		return err
	}
	if err := mapType(&function.DropGlueFor); err != nil {
		return err
	}
	for index := range function.Resources {
		if err := mapType(&function.Resources[index].Type); err != nil {
			return err
		}
	}
	mapOperand := func(value *mir.Operand) error { return mapType(&value.Type) }
	for blockIndex := range function.Blocks {
		for operationIndex := range function.Blocks[blockIndex].Operations {
			operation := &function.Blocks[blockIndex].Operations[operationIndex]
			for _, value := range []*hir.Type{&operation.Type, &operation.OwnerType, &operation.IndexType} {
				if err := mapType(value); err != nil {
					return err
				}
			}
			if err := visitOperands(operation.Operands, mapOperand); err != nil {
				return err
			}
		}
		terminator := &function.Blocks[blockIndex].Terminator
		if err := mapType(&terminator.SwitchType); err != nil {
			return err
		}
		if err := visitTerminatorOperands(terminator, mapOperand); err != nil {
			return err
		}
	}
	return nil
}

func visitOperands(operands []mir.Operand, visit func(*mir.Operand) error) error {
	for index := range operands {
		if err := visit(&operands[index]); err != nil {
			return err
		}
	}
	return nil
}

// Visitation order is part of the stable body's local ID assignment.
func visitTerminatorOperands(terminator *mir.Terminator, visit func(*mir.Operand) error) error {
	if err := visit(&terminator.ReturnValue); err != nil {
		return err
	}
	if err := visitOperands(terminator.Arguments, visit); err != nil {
		return err
	}
	return visitOperands(terminator.SwitchOperands, visit)
}

func mapFunctionSpans(function *mir.Function, transform func(hir.Span) (hir.Span, error)) error {
	mapSpan := func(value *hir.Span) error {
		mapped, err := transform(*value)
		if err != nil {
			return err
		}
		*value = mapped
		return nil
	}
	mapActions := func(values []mir.CleanupAction) error {
		for index := range values {
			if err := mapSpan(&values[index].Binding); err != nil {
				return err
			}
		}
		return nil
	}
	if err := mapSpan(&function.Span); err != nil {
		return err
	}
	for index := range function.Resources {
		if err := mapSpan(&function.Resources[index].Binding); err != nil {
			return err
		}
	}
	for blockIndex := range function.Blocks {
		for operationIndex := range function.Blocks[blockIndex].Operations {
			operation := &function.Blocks[blockIndex].Operations[operationIndex]
			if err := mapSpan(&operation.Span); err != nil {
				return err
			}
			if err := mapSpan(&operation.UnsafeScope); err != nil {
				return err
			}
		}
		terminator := &function.Blocks[blockIndex].Terminator
		if err := mapSpan(&terminator.Span); err != nil {
			return err
		}
		if err := mapSpan(&terminator.UnsafeScope); err != nil {
			return err
		}
	}
	for index := range function.OrderedEvaluations {
		fact := &function.OrderedEvaluations[index]
		if err := mapSpan(&fact.Expression); err != nil {
			return err
		}
		for sequenceIndex := range fact.Sequence {
			if err := mapSpan(&fact.Sequence[sequenceIndex]); err != nil {
				return err
			}
		}
	}
	for index := range function.Calls {
		fact := &function.Calls[index]
		if err := mapSpan(&fact.Call); err != nil {
			return err
		}
		if err := mapSpan(&fact.UnsafeScope); err != nil {
			return err
		}
		for argumentIndex := range fact.ArgumentOrder {
			if err := mapSpan(&fact.ArgumentOrder[argumentIndex]); err != nil {
				return err
			}
		}
	}
	for index := range function.Moves {
		if err := mapSpan(&function.Moves[index].Binding); err != nil {
			return err
		}
		if err := mapSpan(&function.Moves[index].Operand); err != nil {
			return err
		}
	}
	for index := range function.Reassignments {
		fact := &function.Reassignments[index]
		for _, value := range []*hir.Span{&fact.Binding, &fact.Target, &fact.Value} {
			if err := mapSpan(value); err != nil {
				return err
			}
		}
	}
	for index := range function.RegionScopes {
		fact := &function.RegionScopes[index]
		if err := mapSpan(&fact.Region); err != nil {
			return err
		}
		if err := mapSpan(&fact.Reset); err != nil {
			return err
		}
		for placementIndex := range fact.Placements {
			if err := mapSpan(&fact.Placements[placementIndex]); err != nil {
				return err
			}
		}
		if err := mapActions(fact.CleanupBeforeReset); err != nil {
			return err
		}
		for resetIndex := range fact.EarlyResets {
			reset := &fact.EarlyResets[resetIndex]
			if err := mapSpan(&reset.Exit); err != nil {
				return err
			}
			if err := mapSpan(&reset.Reset); err != nil {
				return err
			}
			if err := mapActions(reset.CleanupBeforeReset); err != nil {
				return err
			}
		}
	}
	for index := range function.CleanupPaths {
		if err := mapSpan(&function.CleanupPaths[index].Exit); err != nil {
			return err
		}
		if err := mapActions(function.CleanupPaths[index].Actions); err != nil {
			return err
		}
	}
	for index := range function.ResultBranches {
		fact := &function.ResultBranches[index]
		if err := mapSpan(&fact.Question); err != nil {
			return err
		}
		if err := mapSpan(&fact.ResultExpression); err != nil {
			return err
		}
		if err := mapActions(fact.ErrorCleanupActions); err != nil {
			return err
		}
	}
	for index := range function.TrapPaths {
		if err := mapSpan(&function.TrapPaths[index].Operation); err != nil {
			return err
		}
		if err := mapActions(function.TrapPaths[index].CleanupActions); err != nil {
			return err
		}
	}
	return nil
}

func mapFunctionEntities(function *mir.Function, transform func(string) (string, error)) error {
	mapString := func(value *string) error {
		mapped, err := transform(*value)
		if err != nil {
			return err
		}
		*value = mapped
		return nil
	}
	if err := mapString(&function.ReturnEntity); err != nil {
		return err
	}
	for index := range function.Entities {
		if err := mapString(&function.Entities[index]); err != nil {
			return err
		}
	}
	for index := range function.Resources {
		if err := mapString(&function.Resources[index].Entity); err != nil {
			return err
		}
	}
	for index := range function.DropFlags {
		if err := mapString(&function.DropFlags[index].Entity); err != nil {
			return err
		}
	}
	for index := range function.Loans {
		if err := mapString(&function.Loans[index].Entity); err != nil {
			return err
		}
		if err := mapString(&function.Loans[index].OriginEntity); err != nil {
			return err
		}
	}
	for index := range function.ReturnOrigins {
		if err := mapString(&function.ReturnOrigins[index].Entity); err != nil {
			return err
		}
	}
	for index := range function.RegionValues {
		for _, value := range []*string{&function.RegionValues[index].Entity, &function.RegionValues[index].OperationEntity, &function.RegionValues[index].RegionEntity} {
			if err := mapString(value); err != nil {
				return err
			}
		}
	}
	for index := range function.UnsafeOperations {
		for _, value := range []*string{&function.UnsafeOperations[index].Entity, &function.UnsafeOperations[index].SourceSpanEntity, &function.UnsafeOperations[index].ScopeEntity} {
			if err := mapString(value); err != nil {
				return err
			}
		}
	}
	for blockIndex := range function.Blocks {
		block := &function.Blocks[blockIndex]
		if err := mapString(&block.Entity); err != nil {
			return err
		}
		for operationIndex := range block.Operations {
			operation := &block.Operations[operationIndex]
			for _, value := range []*string{&operation.Entity, &operation.Destination, &operation.ProjectionEntity, &operation.DropFlagEntity} {
				if err := mapString(value); err != nil {
					return err
				}
			}
		}
		if err := mapString(&block.Terminator.Entity); err != nil {
			return err
		}
	}
	return nil
}

var sourceEntityKinds = []string{
	"address-to-pointer", "assembly", "byte-slice-data-address", "byte-slice-from-raw-parts", "call", "cstr-data-address", "cstr-from-raw-parts", "foreign",
	"memory", "mut-byte-slice-from-raw-parts",
	"pointer-byte-offset", "pointer-cast", "pointer-distance", "pointer-offset", "pointer-to-address", "pointer-with-address", "raw-address", "raw-borrow-pointer", "raw-load", "raw-store", "span", "storage-borrow", "storage-borrow-mut", "storage-element-address", "storage-put", "storage-take", "str-data-address", "str-from-raw-parts", "unsafe-scope",
}

func stabilizeSourceEntity(value string, owner hir.PackageID) (string, error) {
	kind, path, suffix, found := sourceEntityParts(value)
	if !found {
		return value, nil
	}
	packageID, sourcePath := hir.SourcePathParts(path)
	if packageID != owner {
		return "", fmt.Errorf("source entity %q belongs to package %d, want %d", value, packageID, owner)
	}
	return kind + ":@/" + sourcePath + suffix, nil
}

func rebindSourceEntity(value string, owner hir.PackageID) (string, error) {
	kind, path, suffix, found := sourceEntityParts(value)
	if !found {
		return value, nil
	}
	if !strings.HasPrefix(path, "@/") || len(path) == 2 {
		return "", fmt.Errorf("stable source entity %q has no package-neutral path", value)
	}
	return kind + ":" + hir.QualifiedSourcePath(owner, strings.TrimPrefix(path, "@/")) + suffix, nil
}

func sourceEntityParts(value string) (kind, path, suffix string, found bool) {
	first := strings.IndexByte(value, ':')
	last := strings.LastIndexByte(value, ':')
	if first <= 0 || last <= first {
		return "", "", "", false
	}
	previous := strings.LastIndexByte(value[:last], ':')
	if previous <= first {
		return "", "", "", false
	}
	kind = value[:first]
	if !slices.Contains(sourceEntityKinds, kind) {
		return "", "", "", false
	}
	if _, err := strconv.Atoi(value[previous+1 : last]); err != nil {
		return "", "", "", false
	}
	if _, err := strconv.Atoi(value[last+1:]); err != nil {
		return "", "", "", false
	}
	return kind, value[first+1 : previous], value[previous:], true
}

func emptySpan(span hir.Span) bool {
	return span.Package == hir.DefaultPackage && span.Source == "" && span.StartByte == 0 && span.EndByte == 0
}
