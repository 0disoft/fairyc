package cbackend

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

const (
	cABIStaticLibraryVersion = "v1"
	CABIHeader               = "fairyc_exports.h"
	CABIStaticLibraryABI     = "fairyc.c-static-library-abi/" + cABIStaticLibraryVersion
)

type CABIExport struct {
	Function string
	Symbol   string
}

type CABILibrary struct {
	Header           string
	Source           string
	ExportedSymbols  []string
	HasRecordExports bool
}

var cABISymbol = regexp.MustCompile("^fairy_[a-zA-Z0-9_]+$")

// EmitCABILibrary emits ordinary verified Fairy MIR and C-callable wrappers
// in one translation unit. All Fairy function names retain internal linkage.
func EmitCABILibrary(program mir.Program, exports []CABIExport, profile Profile) (CABILibrary, error) {
	return EmitCABILibraryWithOptions(program, exports, profile, CABILibraryOptions{})
}

type CABILibraryOptions struct {
	Records bool
}

func EmitCABILibraryWithOptions(program mir.Program, exports []CABIExport, profile Profile, options CABILibraryOptions) (CABILibrary, error) {
	if len(exports) == 0 || profile.Instrumentation != "" {
		return CABILibrary{}, fmt.Errorf("C ABI v1 requires explicit exports and a product profile")
	}
	exports = slices.Clone(exports)
	slices.SortFunc(exports, func(a, b CABIExport) int { return strings.Compare(a.Symbol, b.Symbol) })
	names := make([]string, 0, len(exports))
	seen := make(map[string]bool, len(exports))
	for i, item := range exports {
		if !cABISymbol.MatchString(item.Symbol) || (i != 0 && item.Symbol == exports[i-1].Symbol) {
			return CABILibrary{}, fmt.Errorf("invalid or duplicate C ABI v1 symbol %q", item.Symbol)
		}
		if item.Function == "" || seen[item.Function] {
			return CABILibrary{}, fmt.Errorf("missing or repeated C ABI v1 function %q", item.Function)
		}
		seen[item.Function] = true
		names = append(names, item.Function)
	}
	plan, err := analyzeRootedEmission(context.Background(), program, names[0], profile, false, true, nil, names[1:])
	if err != nil {
		return CABILibrary{}, err
	}
	if err := validateCABILibrary(plan, options.Records); err != nil {
		return CABILibrary{}, err
	}
	indices, err := cABIAdditionalRoots(plan.functions, names)
	if err != nil {
		return CABILibrary{}, err
	}
	e := &emitter{analysis: plan}
	publicRecords := make(map[int]bool)
	transport := func(typ hir.Type) (string, bool) {
		if name, ok := cABIFixedInteger(typ); ok {
			return name, true
		}
		if index, ok := plan.cABIRecord(typ); options.Records && ok {
			publicRecords[index] = true
			return plan.structCTypeName(index), true
		}
		return "", false
	}
	allowed := "fixed-width integers"
	if options.Records {
		allowed += " or flat @repr(C) records of fixed-width integers"
	}
	var declarations, wrappers strings.Builder
	symbols := make([]string, 0, len(exports))
	for i, item := range exports {
		index := indices[i]
		fn := plan.functions[index]
		result, ok := transport(fn.ResultType)
		if !ok {
			if !options.Records {
				return CABILibrary{}, fmt.Errorf("C ABI v1 result of %q must be a fixed-width integer", item.Function)
			}
			return CABILibrary{}, fmt.Errorf("C ABI v1 result of %q only supports %s", item.Function, allowed)
		}
		var parameters, arguments []string
		for n, typ := range fn.ParameterTypes {
			cType, ok := transport(typ)
			if !ok {
				return CABILibrary{}, fmt.Errorf("C ABI v1 parameters of %q must be %s", item.Function, allowed)
			}
			name := fmt.Sprintf("arg%d", n)
			parameters = append(parameters, cType+" "+name)
			arguments = append(arguments, name)
		}
		if len(parameters) == 0 {
			parameters = []string{"void"}
		}
		signature := fmt.Sprintf("%s %s(%s)", result, item.Symbol, strings.Join(parameters, ", "))
		fmt.Fprintf(&declarations, "%s;\n", signature)
		fmt.Fprintf(&wrappers, "\n%s {\n    return fy_fn_%d(%s);\n}\n", signature, index, strings.Join(arguments, ", "))
		symbols = append(symbols, item.Symbol)
	}
	body := declarations.String()
	extraIncludes := ""
	if len(publicRecords) != 0 {
		definitions, err := e.cABIRecordDefinitions(profile, publicRecords)
		if err != nil {
			return CABILibrary{}, err
		}
		e.headerStructs = publicRecords
		body = definitions + body
		extraIncludes = "#include <stddef.h>\n"
		fmt.Fprintf(&e.output, "#include %q\n\n", CABIHeader)
	}
	if err := e.emitUnitPrefix(&e.output); err != nil {
		return CABILibrary{}, err
	}
	if len(publicRecords) == 0 {
		fmt.Fprintf(&e.output, "#include %q\n\n", CABIHeader)
	}
	for i := range plan.functions {
		if err := e.emitFunction(&e.output, i); err != nil {
			return CABILibrary{}, err
		}
	}
	e.output.WriteString(wrappers.String())
	guard := fmt.Sprintf("FAIRYC_C_ABI_%X", sha256.Sum256([]byte(body)))
	header := fmt.Sprintf("/* Fairy C static library ABI %s */\n#ifndef %s\n#define %s\n#include <stdint.h>\n%s\n%s\n#endif\n",
		cABIStaticLibraryVersion, guard, guard, extraIncludes, body)
	return CABILibrary{
		Header: header, Source: e.output.String(), ExportedSymbols: symbols, HasRecordExports: len(publicRecords) != 0,
	}, nil
}

func (plan *emissionAnalysis) cABIRecord(typ hir.Type) (int, bool) {
	index, ok := plan.structByType[typ]
	if !ok {
		return 0, false
	}
	definition := plan.structTypes[index].definition
	if !definition.ReprC || len(definition.Fields) == 0 {
		return 0, false
	}
	for _, field := range definition.Fields {
		if _, ok := cABIFixedInteger(field.Type); !ok {
			return 0, false
		}
	}
	return index, true
}

func (e *emitter) cABIRecordDefinitions(profile Profile, records map[int]bool) (string, error) {
	spec, err := emissionTarget(profile)
	if err != nil {
		return "", err
	}
	classifier, err := cabi.New(spec)
	if err != nil {
		return "", err
	}
	var header strings.Builder
	for index, structure := range e.analysis.structTypes {
		if !records[index] {
			continue
		}
		name := e.analysis.structCTypeName(index)
		if _, err := classifier.Classify(structure.layoutType); err != nil {
			return "", fmt.Errorf("C ABI v1 could not classify %s: %w", name, err)
		}
		var declaration strings.Builder
		if err := e.emitStructTypeWithLabel(&declaration, index, name); err != nil {
			return "", err
		}
		body := declaration.String()
		guard := fmt.Sprintf("FAIRYC_C_ABI_RECORD_%X", sha256.Sum256([]byte(body)))
		fmt.Fprintf(&header, "#ifndef %s\n#define %s\n%s#endif\n\n", guard, guard, body)
	}
	return header.String(), nil
}

func cABIAdditionalRoots(functions []mir.Function, names []string) ([]int, error) {
	indices := make([]int, 0, len(names))
	for _, name := range names {
		index, found := slices.BinarySearchFunc(functions, name, func(fn mir.Function, name string) int {
			return strings.Compare(fn.Name, name)
		})
		if !found || (index+1 < len(functions) && functions[index+1].Name == name) {
			return nil, fmt.Errorf("missing or ambiguous C ABI v1 function %q", name)
		}
		indices = append(indices, index)
	}
	return indices, nil
}

func cABIFixedInteger(typ hir.Type) (string, bool) {
	switch typ {
	case hir.TypeU8:
		return "uint8_t", true
	case hir.TypeI32:
		return "int32_t", true
	case hir.TypeU32:
		return "uint32_t", true
	case hir.TypeI64:
		return "int64_t", true
	case hir.TypeI8, hir.TypeI16, hir.TypeU16, hir.TypeU64:
		return integerTransportCType(typ)
	default:
		return "", false
	}
}

func validateCABILibrary(plan *emissionAnalysis, records bool) error {
	if len(plan.foreignFunctions) != 0 {
		return fmt.Errorf("C ABI v1 does not admit foreign calls")
	}
	for index, fn := range plan.functions {
		if fn.ClosureTarget || fn.InlineBody != "" || fn.DropGlueFor != (hir.Type{}) ||
			len(fn.Effects)+len(fn.Resources)+len(fn.Loans)+len(fn.RegionScopes)+len(fn.UnsafeOperations) != 0 {
			if records {
				return fmt.Errorf("C ABI v1 requires an effect-free body in %q", fn.Name)
			}
			return fmt.Errorf("C ABI v1 requires an effect-free scalar body in %q", fn.Name)
		}
		for _, typ := range plan.localTypes[index] {
			if _, ok := cABIFixedInteger(canonicalCValueType(typ)); ok {
				continue
			}
			if records {
				if _, ok := plan.cABIRecord(typ); ok {
					continue
				}
				return fmt.Errorf("C ABI v1 requires scalar or flat @repr(C) integer record locals in %q", fn.Name)
			}
			return fmt.Errorf("C ABI v1 requires scalar locals in %q", fn.Name)
		}
		for _, block := range fn.Blocks {
			if !plan.reachableBlocks[index][int(block.ID)] {
				continue
			}
			switch block.Terminator.Kind {
			case mir.TerminatorReturn, mir.TerminatorGoto, mir.TerminatorSwitch, mir.TerminatorCall:
			default:
				return fmt.Errorf("C ABI v1 does not admit %s in %q", block.Terminator.Kind, fn.Name)
			}
			for _, op := range block.Operations {
				switch op.Kind {
				case mir.OperationAssign, mir.OperationInitialize, mir.OperationUnary,
					mir.OperationBinary, mir.OperationScalarCast:
					continue
				case mir.OperationStructConstruct, mir.OperationFieldRead:
					if records {
						continue
					}
				}
				return fmt.Errorf("C ABI v1 does not admit %s in %q", op.Kind, fn.Name)
			}
		}
	}
	return nil
}
