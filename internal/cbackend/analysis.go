package cbackend

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type emissionRequest struct {
	entry            string
	additionalRoots  []string
	storageTransfers bool
	library          bool
	cxx23            bool
	recordReach      func(from, to *mir.Function, reason string)
}

// prepareEmission resolves the target, verifies and admits MIR, and computes
// the layouts and requirements shared by the different output paths.
func prepareEmission(ctx context.Context, program mir.Program, profile Profile, request emissionRequest) (*emissionAnalysis, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var targetSpec target.Spec
	var err error
	if request.library && profile == (Profile{Target: target.Wasm32Emscripten, Dialect: DialectC11}) {
		var ok bool
		targetSpec, ok = target.Lookup(target.Wasm32Emscripten)
		if !ok || !target.Operations(profile.Target, target.Host{}).LinkLibrary {
			return nil, fmt.Errorf("wasm32 library profile unavailable")
		}
		err = target.Validate(targetSpec)
	} else {
		targetSpec, err = emissionTarget(profile)
	}
	if err != nil {
		return nil, err
	}
	if program.USize() != target.USize(targetSpec.ID) {
		return nil, CapabilityError{Feature: "MIR usize width does not match C target"}
	}
	caps := admission.Capabilities{Storage: admission.StorageQueries}
	if request.storageTransfers {
		caps.Storage = admission.StorageTransfers
	}
	failures, err := mir.VerifyWithCapabilitiesContext(ctx, program, caps)
	if err != nil {
		return nil, err
	}
	if len(failures) != 0 {
		return nil, fmt.Errorf("C emission requires verified MIR: %s at %s", failures[0].Code, failures[0].Entity)
	}
	cScalars, err := foreignScalars(targetSpec)
	if err != nil {
		return nil, err
	}
	layoutEngine, err := layout.New(targetSpec)
	if err != nil {
		return nil, fmt.Errorf("create C resource layout engine: %w", err)
	}
	structTypes, structByType, enumTypes, enumByType, err := prepareAggregateTypes(program.StructTypes, program.EnumTypes, layoutEngine)
	if err != nil {
		return nil, err
	}
	resourceTypes, resourceByType, err := prepareResourceTypes(program.ResourceTypes, layoutEngine, structTypes, structByType, enumTypes, enumByType)
	if err != nil {
		return nil, err
	}
	functions := slices.Clone(program.Functions)
	slices.SortFunc(functions, func(left, right mir.Function) int {
		return strings.Compare(left.Name, right.Name)
	})
	bySymbol, entryIndex, err := indexFunctions(functions, request.entry)
	if err != nil {
		return nil, err
	}
	var roots []int
	if request.library {
		roots, err = cABIAdditionalRoots(functions, request.additionalRoots, "C ABI "+cABIStaticLibraryVersion)
	} else {
		roots, err = privateApplicationRoots(functions, request.entry, request.additionalRoots)
	}
	if err != nil {
		return nil, err
	}
	reachable, reachableForeign, err := traceReachableFunctionIndices(program, functions, bySymbol, entryIndex, request.recordReach, roots...)
	if err != nil {
		return nil, err
	}
	if profile.Target == target.AArch64AppleDarwin && len(reachableForeign) != 0 {
		return nil, CapabilityError{Feature: "foreign calls are unavailable in the Apple Silicon preview"}
	}
	functions = filterFunctions(functions, reachable)
	structTypes, structByType, enumTypes, enumByType, resourceTypes, resourceByType =
		filterReachableAggregateTypes(functions, program.ForeignFunctions, reachableForeign,
			structTypes, enumTypes, resourceTypes)
	// C handles register assignment, but validate each public representation
	// against the same classifier that drives native function signatures.
	if len(structTypes) > 0 && (profile.Target == target.X8664LinuxGNU || profile.Target == target.RISCV64LinuxGNU) {
		engine, err := cabi.New(targetSpec)
		if err != nil {
			return nil, err
		}
		for _, record := range structTypes {
			if !record.definition.ReprC {
				continue
			}
			class, err := engine.Classify(record.layoutType)
			if err != nil {
				return nil, fmt.Errorf("classify %s: %w", record.definition.Name, err)
			}
			if class.SizeBytes != record.layout.SizeBytes || class.AlignmentBytes != record.layout.AlignmentBytes {
				return nil, fmt.Errorf("C ABI layout mismatch for %s", record.definition.Name)
			}
		}
	}
	if request.cxx23 {
		if err := checkCXX23Subset(ctx, functions, program.ForeignFunctions, reachableForeign, structTypes, structByType); err != nil {
			return nil, err
		}
	}
	arrayTypes, arrayByType, err := prepareScalarArrayTypes(functions, structTypes)
	if err != nil {
		return nil, err
	}
	taggedTypes, taggedByType, err := prepareTaggedTypes(
		functions, structTypes, structByType, enumTypes, enumByType, resourceTypes, resourceByType, arrayByType, layoutEngine,
	)
	if err != nil {
		return nil, err
	}
	byteStringStorage, err := collectByteStringStorage(functions)
	if err != nil {
		return nil, err
	}
	stringStorage, err := collectStringStorage(functions)
	if err != nil {
		return nil, err
	}
	cStringStorage, err := collectCStringStorage(functions)
	if err != nil {
		return nil, err
	}
	foreignFunctions := slices.Clone(program.ForeignFunctions)
	slices.SortFunc(foreignFunctions, func(left, right mir.ForeignFunction) int {
		if value := strings.Compare(left.LinkName, right.LinkName); value != 0 {
			return value
		}
		return int(left.Symbol - right.Symbol)
	})
	foreignFunctions, foreignBySymbol, err := normalizeForeignFunctions(foreignFunctions)
	if err != nil {
		return nil, err
	}
	for symbol := range bySymbol {
		if _, collision := foreignBySymbol[symbol]; collision {
			return nil, fmt.Errorf("MIR symbol %d is both internal and foreign", symbol)
		}
	}
	foreignFunctions, foreignBySymbol, err = filterForeignFunctions(foreignFunctions, foreignBySymbol, reachableForeign)
	if err != nil {
		return nil, err
	}
	checkedFailures := assertedCheckedFailuresForC(program.USize(), functions)
	value := &analysisBuilder{
		layoutEngine: layoutEngine,
		emissionAnalysis: emissionAnalysis{ctx: ctx,
			profile:            profile,
			reachableBlocks:    make([][]bool, len(functions)),
			storageLayouts:     make(map[hir.Type]ValueStorageLayout),
			targetSpec:         targetSpec,
			usize:              program.USize(),
			functions:          functions,
			bySymbol:           make(map[hir.SymbolID]int, len(functions)),
			nonReturning:       nonReturningFunctionsForC(program.USize(), functions, checkedFailures),
			checkedFailures:    checkedFailures,
			foreignFunctions:   foreignFunctions,
			foreignBySymbol:    foreignBySymbol,
			entryIndex:         -1,
			arrayTypes:         arrayTypes,
			arrayByType:        arrayByType,
			structTypes:        structTypes,
			structByType:       structByType,
			enumTypes:          enumTypes,
			enumByType:         enumByType,
			resourceTypes:      resourceTypes,
			resourceByType:     resourceByType,
			taggedTypes:        taggedTypes,
			taggedByType:       taggedByType,
			resourceLocals:     make([]map[hir.SymbolID]mir.ResourceLocal, len(functions)),
			features:           make(map[string]struct{}),
			usedForeignSymbols: make(map[string]struct{}),
			storageTransfers:   request.storageTransfers,
			trapCategories:     make(map[string]struct{}),
			dynamicTrapTargets: make(map[int]map[mir.BlockID]struct{}),
			localTypes:         make([]map[mir.LocalID]hir.Type, len(functions)),
			cScalars:           cScalars,
			floatingScalars:    floatingScalarsForTarget(targetSpec),
			instrumentation:    profile.Instrumentation,
			byteStringStorage:  byteStringStorage,
			stringStorage:      stringStorage,
			cStringStorage:     cStringStorage,
		}}
	if len(byteStringStorage) != 0 {
		value.features["static-byte-string"] = struct{}{}
	}
	if len(stringStorage) != 0 {
		value.features["static-utf8-string"] = struct{}{}
	}
	if len(cStringStorage) != 0 {
		value.features["static-c-string"] = struct{}{}
	}
	if len(structTypes) != 0 {
		value.features["inert-struct"] = struct{}{}
	}
	if len(arrayTypes) != 0 {
		value.features["scalar-fixed-array"] = struct{}{}
	}
	if len(enumTypes) != 0 {
		value.features["inert-enum"] = struct{}{}
	}
	for _, structure := range structTypes {
		for _, field := range structure.definition.Fields {
			value.recordScalarTaggedFeature(field.Type)
		}
		if structure.definition.ReprC {
			value.features["repr-c-struct"] = struct{}{}
			for _, field := range structure.definition.Fields {
				value.recordCScalarFeature(field.Type)
			}
		}
	}
	for _, enumeration := range enumTypes {
		if enumeration.definition.CBase != "" {
			value.recordCScalarFeature(hir.ParseType(strings.ReplaceAll(enumeration.definition.CBase, ".", "::")))
		}
		for _, variant := range enumeration.definition.Variants {
			for _, field := range variant.Fields {
				value.recordScalarTaggedFeature(field.Type)
			}
		}
	}
	for _, resource := range resourceTypes {
		value.features[resource.feature] = struct{}{}
		if resource.definition.DropKind == hir.ResourceDropNonEmpty {
			value.features["non-empty-resource-drop"] = struct{}{}
		}
	}
	for index := range functions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		function := &functions[index]
		if _, collision := value.foreignBySymbol[function.Symbol]; collision {
			return nil, fmt.Errorf("MIR symbol %d is both internal and foreign", function.Symbol)
		}
		if _, duplicate := value.bySymbol[function.Symbol]; duplicate {
			return nil, fmt.Errorf("duplicate MIR function symbol %d", function.Symbol)
		}
		value.bySymbol[function.Symbol] = index
		if function.Name == request.entry {
			if value.entryIndex >= 0 {
				return nil, fmt.Errorf("duplicate C entry function %q", request.entry)
			}
			value.entryIndex = index
		}
		locals := make(map[hir.SymbolID]mir.ResourceLocal, len(function.Resources))
		for _, resource := range function.Resources {
			if _, duplicate := locals[resource.Symbol]; duplicate {
				return nil, fmt.Errorf("duplicate resource local %d in %s", resource.Symbol, function.Name)
			}
			locals[resource.Symbol] = resource
		}
		value.resourceLocals[index] = locals
	}
	if value.entryIndex < 0 {
		return nil, fmt.Errorf("C entry function %q is missing", request.entry)
	}
	if err := value.inspectForeignFunctions(); err != nil {
		return nil, err
	}
	if err := value.inspectEnumTypes(); err != nil {
		return nil, err
	}
	entryFunction := &functions[value.entryIndex]
	if !request.library && (len(entryFunction.Parameters) != 0 || entryFunction.ResultType != hir.TypeI32) {
		return nil, fmt.Errorf("C entry %q must have type fn() -> i32", request.entry)
	}
	for index := range functions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		localTypes, err := value.inferLocalTypes(index)
		if err != nil {
			return nil, err
		}
		value.localTypes[index] = localTypes
		for _, typ := range localTypes {
			if _, _, pointer := hir.RawPointerElement(typ); pointer {
				value.recordCScalarFeature(typ)
			}
		}
	}
	for index := range functions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := value.inspectFunction(index); err != nil {
			return nil, err
		}
	}
	value.prepareExecutableRequirements()
	if err := value.prepareDropTraceSites(); err != nil {
		return nil, err
	}

	// Detach the published plan from the builder allocation, so output does not
	// retain the analysis-only layout engine through an interior pointer.
	plan := value.emissionAnalysis
	return &plan, nil
}

// CheckApplication runs the actual C admission and layout pass without emitting source.
func CheckApplication(ctx context.Context, p mir.Program, entry string, profile Profile, storage bool) error {
	_, err := prepareEmission(ctx, p, profile, emissionRequest{entry: entry, storageTransfers: storage})
	return err
}

// ApplicationForeignSymbols reports the foreign calls reachable by C emission
// without generating source or counting unreferenced SDK declarations.
func ApplicationForeignSymbols(ctx context.Context, p mir.Program, entry string, profile Profile, storage bool) ([]string, error) {
	plan, err := prepareEmission(ctx, p, profile, emissionRequest{entry: entry, storageTransfers: storage})
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(plan.usedForeignSymbols)), nil
}
