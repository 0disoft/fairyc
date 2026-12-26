package cbackend

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

const (
	cABIStaticLibraryVersion = "v1"
	CABIHeader               = "fairyc_exports.h"
	CABIStaticLibraryABI     = cabi.StaticLibraryABI1
	CABINestedRecordABI      = cabi.StaticLibraryABI2
	CABIByteArrayRecordABI   = cabi.StaticLibraryABI3
	CABIIntegerArrayABI      = cabi.StaticLibraryABI4
	maxCABINestedRecordDepth = 8
)

type CABIExport struct {
	Function string
	Symbol   string
}

type CABILibrary struct {
	HostDeclarations string
	BrowserFunctions []BrowserFunction
	Browser          BrowserProfile
	ABI              string
	Header           string
	Source           string
	ExportedSymbols  []string
	HasRecordExports bool
	BundleName       string
	Interface        *cabi.LibraryInterface
}

var cABISymbol = regexp.MustCompile("^fairy_[a-zA-Z0-9_]+$")
var cABIBundleName = regexp.MustCompile("^[a-z][a-z0-9]{0,31}$")

// ValidCABIBundleName admits portable suffixes for C, CMake, and filenames.
func ValidCABIBundleName(name string) bool {
	return cABIBundleName.MatchString(name)
}

func (library CABILibrary) HeaderName() string {
	if library.BundleName == "" {
		return CABIHeader
	}
	return library.ArchiveStem() + ".h"
}

func (library CABILibrary) ArchiveStem() string {
	if library.BundleName == "" {
		return "fairyc_exports"
	}
	return "fairyc_" + library.BundleName + "_exports"
}

// EmitCABILibrary emits ordinary verified Fairy MIR and C-callable wrappers
// in one translation unit. All Fairy function names retain internal linkage.
func EmitCABILibrary(program mir.Program, exports []CABIExport, profile Profile) (CABILibrary, error) {
	return EmitCABILibraryWithOptions(program, exports, profile, CABILibraryOptions{})
}

type CABILibraryOptions struct {
	BrowserF32Bits  bool
	BrowserCells    bool
	BrowserRuntime  bool
	BrowserFrames   bool
	BrowserFramesV2 bool `json:",omitempty"`
	Records         bool
	NestedRecords   bool
	ByteArrays      bool
	IntegerArrays   bool
	BundleName      string
	Report          bool
	CXX23           bool
}

func (options CABILibraryOptions) Version() string {
	if options.IntegerArrays {
		return "v4"
	}
	if options.ByteArrays {
		return "v3"
	}
	if options.NestedRecords {
		return "v2"
	}
	return cABIStaticLibraryVersion
}

func EmitCABILibraryWithOptions(program mir.Program, exports []CABIExport, profile Profile, options CABILibraryOptions) (CABILibrary, error) {
	return emitCABILibrary(program, exports, profile, options, nil)
}

// EmitHostLibrary admits only explicitly named C integer imports in a native shared library.
func EmitHostLibrary(program mir.Program, exports []CABIExport, imports []string, profile Profile) (CABILibrary, error) {
	if profile.Dialect != DialectC11 || (profile.Target != target.X8664LinuxGNU && profile.Target != target.X8664WindowsMSVC) {
		return CABILibrary{}, fmt.Errorf("unsupported host C profile")
	}
	return emitCABILibrary(program, exports, profile, CABILibraryOptions{}, imports)
}

func emitCABILibrary(program mir.Program, exports []CABIExport, profile Profile, options CABILibraryOptions, imports []string) (CABILibrary, error) {
	library := CABILibrary{BundleName: options.BundleName}
	if options.BundleName != "" && !ValidCABIBundleName(options.BundleName) {
		return CABILibrary{}, fmt.Errorf("invalid C ABI bundle name %q", options.BundleName)
	}
	version := options.Version()
	library.ABI = "fairyc.c-static-library-abi/" + version
	if options.IntegerArrays {
		options.ByteArrays = true
	}
	if options.ByteArrays {
		options.NestedRecords = true
	}
	if options.NestedRecords {
		options.Records = true
	}
	label := "C ABI " + version
	if len(exports) == 0 || profile.Instrumentation != "" {
		return CABILibrary{}, fmt.Errorf("%s requires explicit exports and a product profile", label)
	}
	if profile.Target == target.AArch64AppleDarwin && (options.CXX23 || options.NestedRecords) {
		return CABILibrary{}, fmt.Errorf("Apple Silicon C ABI preview supports C11 integers and flat integer records")
	}
	if profile.Target == target.AArch64LinuxGNU && options.NestedRecords {
		return CABILibrary{}, fmt.Errorf("ARM64 C ABI preview supports C11 integers and flat integer records")
	}
	exports = slices.Clone(exports)
	slices.SortFunc(exports, func(a, b CABIExport) int { return strings.Compare(a.Symbol, b.Symbol) })
	names := make([]string, 0, len(exports))
	seen := make(map[string]bool, len(exports))
	for i, item := range exports {
		if !cABISymbol.MatchString(item.Symbol) || (i != 0 && item.Symbol == exports[i-1].Symbol) {
			return CABILibrary{}, fmt.Errorf("invalid or duplicate %s symbol %q", label, item.Symbol)
		}
		if options.CXX23 && cxxReservedIdentifier(item.Symbol) {
			return CABILibrary{}, fmt.Errorf("C++23 cannot declare C ABI symbol %q: reserved identifier", item.Symbol)
		}
		if item.Function == "" || seen[item.Function] {
			return CABILibrary{}, fmt.Errorf("missing or repeated %s function %q", label, item.Function)
		}
		seen[item.Function] = true
		names = append(names, item.Function)
	}
	if options.BrowserF32Bits && profile.Target != target.Wasm32Emscripten {
		return CABILibrary{}, fmt.Errorf("--f32-bits requires wasm32-unknown-emscripten")
	}
	if options.BrowserRuntime && profile.Target != target.Wasm32Emscripten {
		return CABILibrary{}, fmt.Errorf("--abi5-runtime requires wasm32-unknown-emscripten")
	}
	if options.BrowserCells && profile.Target != target.Wasm32Emscripten {
		return CABILibrary{}, fmt.Errorf("--abi5-cells requires wasm32-unknown-emscripten")
	}
	frames := options.BrowserFrames || options.BrowserFramesV2
	if frames && (profile.Target != target.Wasm32Emscripten || len(exports) != 1 || exports[0].Symbol != "fairy_step") {
		flag := "--frame-buffer"
		if options.BrowserFramesV2 {
			flag = "--frame-buffer-v2"
		}
		return CABILibrary{}, fmt.Errorf("%s requires one wasm32 export named fairy_step", flag)
	}
	if profile.Target == target.Wasm32Emscripten {
		var ok bool
		library.Browser, ok = options.BrowserProfile()
		if !ok {
			return CABILibrary{}, fmt.Errorf("wasm32 requires scalar library options")
		}
		if err := backend.CheckBrowserLibrary(program, names, options.allowForeign()); err != nil {
			return CABILibrary{}, err
		}
	}
	analysis, err := prepareEmission(context.Background(), program, profile, emissionRequest{
		entry: names[0], additionalRoots: names[1:], library: true,
	})
	if err != nil {
		return CABILibrary{}, err
	}
	plan := analysis
	if options.BundleName != "" {
		named := *analysis
		named.cABIRecordPrefix = "fairyc_" + options.BundleName + "_"
		plan = &named
	}
	if options.Report {
		library.Interface = &cabi.LibraryInterface{
			Schema: cabi.LibraryInterfaceSchema, Target: plan.targetSpec.ID, ABI: library.ABI,
			Functions: make([]cabi.LibraryFunction, 0, len(exports)), Records: []cabi.LibraryRecord{},
		}
	}
	recordDepths := plan.cABIRecordDepths(options)
	if err := validateCABILibrary(plan, options, recordDepths, label, imports); err != nil {
		return CABILibrary{}, err
	}
	if imports != nil {
		library.HostDeclarations = hostDeclarations(plan.foreignFunctions)
	}
	indices, err := cABIAdditionalRoots(plan.functions, names, label)
	if err != nil {
		return CABILibrary{}, err
	}
	e := &emitter{analysis: plan}
	publicRecords := make(map[int]bool)
	var includeRecord func(int)
	includeRecord = func(index int) {
		if publicRecords[index] {
			return
		}
		publicRecords[index] = true
		for _, field := range plan.structTypes[index].definition.Fields {
			if dependency, ok := plan.structByType[field.Type]; ok {
				includeRecord(dependency)
			}
		}
	}
	transport := func(typ hir.Type) (string, bool) {
		if options.BrowserF32Bits && typ == hir.TypeF32 {
			return "uint32_t", true
		}
		if name, ok := cABIFixedInteger(typ); ok {
			return name, true
		}
		if index, ok := plan.structByType[typ]; ok && recordDepths[typ] > 0 {
			includeRecord(index)
			return plan.structCTypeName(index), true
		}
		return "", false
	}
	allowed := "fixed-width integers"
	if options.NestedRecords {
		allowed += fmt.Sprintf(" or @repr(C) records of fixed-width integers or other such records (depth at most %d)", maxCABINestedRecordDepth)
		if options.IntegerArrays {
			allowed += fmt.Sprintf(", allowing u8, u16 and i32 array fields of length 1..%d", hir.MaxExecutableFixedArrayElements)
		} else if options.ByteArrays {
			allowed += fmt.Sprintf(", allowing u8[1..%d] fields", hir.MaxExecutableFixedArrayElements)
		}
	} else if options.Records {
		allowed += " or flat @repr(C) records of fixed-width integers"
	}
	var declarations, wrappers strings.Builder
	symbols := make([]string, 0, len(exports))
	for i, item := range exports {
		index := indices[i]
		fn := plan.functions[index]
		if frames && (fn.ResultType != hir.TypeI32 || !slices.Equal(fn.ParameterTypes, []hir.Type{hir.TypeI32, hir.TypeI32})) {
			return CABILibrary{}, &FrameSignatureError{Parameters: fn.ParameterTypes, Result: fn.ResultType}
		}
		result, ok := transport(fn.ResultType)
		if !ok {
			if !options.Records {
				return CABILibrary{}, fmt.Errorf("%s result of %q must be a fixed-width integer", label, item.Function)
			}
			return CABILibrary{}, fmt.Errorf("%s result of %q only supports %s", label, item.Function, allowed)
		}
		var parameters, arguments []string
		var signatureTypes []cabi.LibraryType
		if library.Interface != nil {
			signatureTypes = make([]cabi.LibraryType, 0, len(fn.ParameterTypes))
		}
		for n, typ := range fn.ParameterTypes {
			cType, ok := transport(typ)
			if !ok {
				return CABILibrary{}, fmt.Errorf("%s parameters of %q must be %s", label, item.Function, allowed)
			}
			name := fmt.Sprintf("arg%d", n)
			parameters = append(parameters, cType+" "+name)
			if typ == hir.TypeF32 {
				name = "fy_f32_from_bits(" + name + ")"
			}
			arguments = append(arguments, name)
			if library.Interface != nil {
				signatureTypes = append(signatureTypes, cabi.LibraryType{C: cType})
			}
		}
		if len(parameters) == 0 {
			parameters = []string{"void"}
		}
		signature := fmt.Sprintf("%s %s(%s)", result, item.Symbol, strings.Join(parameters, ", "))
		fmt.Fprintf(&declarations, "%s;\n", signature)
		call := fmt.Sprintf("fy_fn_%d(%s)", index, strings.Join(arguments, ", "))
		if fn.ResultType == hir.TypeF32 {
			call = "fy_f32_to_bits(" + call + ")"
		}
		fmt.Fprintf(&wrappers, "\n%s {\n    return %s;\n}\n", signature, call)
		symbols = append(symbols, item.Symbol)
		if profile.Target == target.Wasm32Emscripten {
			signature := BrowserFunction{Symbol: item.Symbol, Parameters: make([]string, len(fn.ParameterTypes)), Result: browserType(fn.ResultType)}
			for i, t := range fn.ParameterTypes {
				signature.Parameters[i] = browserType(t)
			}
			library.BrowserFunctions = append(library.BrowserFunctions, signature)
		}
		if library.Interface != nil {
			library.Interface.Functions = append(library.Interface.Functions, cabi.LibraryFunction{
				Symbol: item.Symbol, Result: cabi.LibraryType{C: result}, Parameters: signatureTypes,
			})
		}
	}
	if frames {
		symbols = appendFrameAPI(&declarations, &wrappers, symbols, &library.BrowserFunctions, options.BrowserFramesV2)
	}
	body := declarations.String()
	if options.CXX23 || (imports != nil && profile.Target == target.X8664WindowsMSVC) {
		body = "#ifdef __cplusplus\nextern \"C\" {\n#endif\n" + body + "#ifdef __cplusplus\n}\n#endif\n"
	}
	extraIncludes := ""
	if len(publicRecords) != 0 {
		definitions, err := e.cABIRecordDefinitions(publicRecords, label, library.Interface, options.CXX23)
		if err != nil {
			return CABILibrary{}, err
		}
		e.headerStructs = publicRecords
		body = definitions + body
		extraIncludes = "#include <stddef.h>\n"
		fmt.Fprintf(&e.output, "#include %q\n\n", library.HeaderName())
	}
	if options.BrowserCells {
		e.output.WriteString(cellHelpers)
	}
	if err := e.emitUnitPrefix(&e.output); err != nil {
		return CABILibrary{}, err
	}
	if len(publicRecords) == 0 {
		fmt.Fprintf(&e.output, "#include %q\n\n", library.HeaderName())
	}
	for i := range plan.functions {
		if err := e.emitFunction(&e.output, i); err != nil {
			return CABILibrary{}, err
		}
	}
	if options.BrowserF32Bits {
		e.output.WriteString(browserF32Helpers)
	}
	e.output.WriteString(wrappers.String())
	guard := fmt.Sprintf("FAIRYC_C_ABI_%X", sha256.Sum256([]byte(body)))
	header := fmt.Sprintf("/* Fairy C static library ABI %s */\n#ifndef %s\n#define %s\n#include <stdint.h>\n%s\n%s\n#endif\n",
		version, guard, guard, extraIncludes, body)
	library.Header, library.Source = header, e.output.String()
	library.ExportedSymbols, library.HasRecordExports = symbols, len(publicRecords) != 0
	return library, nil
}

func (plan *emissionAnalysis) cABIRecordDepths(options CABILibraryOptions) map[hir.Type]int {
	if !options.Records {
		return nil
	}
	depths := make(map[hir.Type]int)
	// The emission plan orders struct dependencies before their consumers.
	for _, structure := range plan.structTypes {
		definition := structure.definition
		if !definition.ReprC || len(definition.Fields) == 0 {
			continue
		}
		depth := 1
		for _, field := range definition.Fields {
			if _, ok := cABIFixedInteger(field.Type); ok {
				continue
			}
			if options.arrayField(field.Type) {
				continue
			}
			nested := depths[field.Type]
			if !options.NestedRecords || nested == 0 {
				depth = 0
				break
			}
			depth = max(depth, nested+1)
		}
		if depth > 0 && depth <= maxCABINestedRecordDepth {
			depths[definition.Type] = depth
		}
	}
	return depths
}

func (options CABILibraryOptions) arrayField(typ hir.Type) bool {
	if !options.ByteArrays || !hir.ReprCArrayField(typ) {
		return false
	}
	element, length, ok := hir.FixedArrayParts(typ)
	if !ok {
		return false
	}
	ctype, ok := cABIFixedInteger(element)
	if !ok {
		return false
	}
	if options.IntegerArrays {
		return cabi.ValidStaticLibraryArrayField(CABIIntegerArrayABI, ctype, length)
	}
	return cabi.ValidStaticLibraryArrayField(CABIByteArrayRecordABI, ctype, length)
}

func (e *emitter) cABIRecordDefinitions(records map[int]bool, label string, report *cabi.LibraryInterface, cxx23 bool) (string, error) {
	var classifier *cabi.Engine
	if e.analysis.targetSpec.ID != target.AArch64AppleDarwin {
		var err error
		classifier, err = cabi.New(e.analysis.targetSpec)
		if err != nil {
			return "", err
		}
	}
	var header strings.Builder
	for index, structure := range e.analysis.structTypes {
		if !records[index] {
			continue
		}
		name := e.analysis.structCTypeName(index)
		if cxx23 {
			if err := validateCXXRecordNames(strings.TrimPrefix(name, "struct "), structure.definition.Fields); err != nil {
				return "", err
			}
		}
		if classifier != nil {
			if _, err := classifier.Classify(structure.layoutType); err != nil {
				return "", fmt.Errorf("%s could not classify %s: %w", label, name, err)
			}
		} else if structure.layout.SizeBytes > 16 {
			// Apple Clang owns call lowering. Only expose the closed flat record ABI.
			return "", fmt.Errorf("%s requires Apple Silicon records of at most 16 bytes", label)
		}
		var declaration strings.Builder
		if err := e.emitStructDeclaration(&declaration, index); err != nil {
			return "", err
		}
		var assertions strings.Builder
		e.emitStructLayoutAssertions(&assertions, index, name, "_Static_assert", "_Alignof")
		// Keep the same record guard so C can include legacy and dual-language
		// bundles that share a public record in one translation unit.
		guard := fmt.Sprintf("FAIRYC_C_ABI_RECORD_%X", sha256.Sum256([]byte(declaration.String()+assertions.String()+"\n")))
		fmt.Fprintf(&header, "#ifndef %s\n#define %s\n%s", guard, guard, declaration.String())
		if cxx23 {
			header.WriteString("#ifdef __cplusplus\n")
			e.emitStructLayoutAssertions(&header, index, name, "static_assert", "alignof")
			header.WriteString("#else\n")
		}
		header.WriteString(assertions.String())
		if cxx23 {
			header.WriteString("#endif\n")
		}
		header.WriteString("\n#endif\n\n")
		if report != nil {
			record := cabi.LibraryRecord{
				Tag: strings.TrimPrefix(name, "struct "), SizeBytes: structure.layout.SizeBytes,
				AlignmentBytes: structure.layout.AlignmentBytes, Fields: make([]cabi.LibraryField, 0, len(structure.definition.Fields)),
			}
			for fieldIndex, field := range structure.definition.Fields {
				typ, length := field.Type, uint64(0)
				if e.analysis.reprCArrayField(typ) {
					typ, length, _ = hir.FixedArrayParts(typ)
				}
				transport, err := e.analysis.cValueType(typ)
				if err != nil {
					return "", err
				}
				record.Fields = append(record.Fields, cabi.LibraryField{
					Name: field.Name, Type: cabi.LibraryType{C: transport, ArrayLength: length},
					OffsetBytes: structure.layout.Fields[fieldIndex].OffsetBytes,
				})
			}
			report.Records = append(report.Records, record)
		}
	}
	if report != nil {
		slices.SortFunc(report.Records, func(a, b cabi.LibraryRecord) int { return strings.Compare(a.Tag, b.Tag) })
	}
	return header.String(), nil
}

func cABIAdditionalRoots(functions []mir.Function, names []string, label string) ([]int, error) {
	indices := make([]int, 0, len(names))
	for _, name := range names {
		index, found := slices.BinarySearchFunc(functions, name, func(fn mir.Function, name string) int {
			return strings.Compare(fn.Name, name)
		})
		if !found || (index+1 < len(functions) && functions[index+1].Name == name) {
			return nil, fmt.Errorf("missing or ambiguous %s function %q", label, name)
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

// HostSignatureSupported checks transport types without requiring an emittable effect graph.
func HostSignatureSupported(params []hir.Type, result hir.Type, allowVoid bool) bool {
	for _, t := range params {
		if _, ok := cABIFixedInteger(t); !ok {
			return false
		}
	}
	_, ok := cABIFixedInteger(result)
	return ok || (allowVoid && result == hir.TypeVoid)
}

func validateCABILibrary(plan *emissionAnalysis, options CABILibraryOptions, recordDepths map[hir.Type]int, label string, imports []string) error {
	allow := options.allowForeign()
	if imports != nil {
		if len(plan.foreignFunctions) != len(imports) {
			return fmt.Errorf("host imports must match reachable C declarations")
		}
		allow = func(f mir.ForeignFunction) bool {
			if f.ABI != "C" || !slices.Contains(imports, f.LinkName) {
				return false
			}
			return HostSignatureSupported(f.ParameterTypes, f.ResultType, true)
		}
	}
	for _, f := range plan.foreignFunctions {
		if allow == nil {
			return fmt.Errorf("%s does not admit foreign calls", label)
		}
		if !allow(f) {
			if imports != nil {
				return fmt.Errorf("unsupported host import %q", f.LinkName)
			}
			return fmt.Errorf("unsupported browser primitive %q", f.LinkName)
		}
	}
	for index, fn := range plan.functions {
		if fn.ClosureTarget || fn.InlineBody != "" || fn.DropGlueFor != (hir.Type{}) ||
			len(fn.Effects)+len(fn.Resources)+len(fn.RegionScopes) != 0 || (len(fn.Loans) != 0 && !options.BrowserF32Bits) || !allowedLibraryUnsafe(fn, allow != nil) {
			if options.Records {
				return fmt.Errorf("%s requires an effect-free body in %q", label, fn.Name)
			}
			return fmt.Errorf("C ABI v1 requires an effect-free scalar body in %q", fn.Name)
		}
		fixedResults, readInputs := intrinsicLocals(fn)
		for local, typ := range plan.localTypes[index] {
			if plan.targetSpec.ID == target.Wasm32Emscripten && readInputs[local] && typ == hir.SharedBorrow(hir.TypeByteSlice) {
				continue
			}
			if fixedResults[local] {
				continue
			}
			if plan.targetSpec.ID == target.Wasm32Emscripten && typ == hir.TypeF64 {
				return fmt.Errorf("browser Wasm libraries do not support f64 in %q", fn.Name)
			}
			if options.BrowserF32Bits && browserF32Storage(plan, typ) {
				continue
			}
			if plan.targetSpec.ID == target.Wasm32Emscripten && (typ == hir.TypeUSize || typ == hir.TypeBool) {
				continue
			}
			if _, ok := cABIFixedInteger(canonicalCValueType(typ)); ok {
				continue
			}
			if options.Records {
				if recordDepths[typ] > 0 || options.arrayField(typ) {
					continue
				}
				if options.IntegerArrays {
					return fmt.Errorf("%s requires fixed-width integer, supported integer array or supported @repr(C) record locals in %q", label, fn.Name)
				} else if options.ByteArrays {
					return fmt.Errorf("%s requires fixed-width integer, byte array or supported @repr(C) record locals in %q", label, fn.Name)
				}
				if options.NestedRecords {
					return fmt.Errorf("%s requires scalar or @repr(C) integer record locals of depth at most %d in %q", label, maxCABINestedRecordDepth, fn.Name)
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
			case mir.TerminatorTrap:
				if plan.targetSpec.ID != target.Wasm32Emscripten {
					return fmt.Errorf("%s does not admit %s in %q", label, block.Terminator.Kind, fn.Name)
				}
			default:
				return fmt.Errorf("%s does not admit %s in %q", label, block.Terminator.Kind, fn.Name)
			}
			for _, op := range block.Operations {
				switch op.Kind {
				case mir.OperationMemory:
					if _, ok := hir.Endian(op.Operator); ok {
						continue
					}
					if _, _, ok := hir.FixedIntegerSignature(op.Operator); ok {
						continue
					}
				case mir.OperationResultSwitch, mir.OperationResultPayload:
					if len(op.Operands) == 1 && op.Operands[0].Kind == mir.OperandLocal && fixedResults[op.Operands[0].Local] {
						continue
					}
				case mir.OperationArithmeticCheck, mir.OperationCheckedDivision, mir.OperationUse:
					if plan.targetSpec.ID == target.Wasm32Emscripten {
						continue
					}
				case mir.OperationAssign, mir.OperationInitialize, mir.OperationUnary,
					mir.OperationBinary, mir.OperationScalarCast:
					continue
				case mir.OperationArrayBorrowView, mir.OperationViewIndexCheck, mir.OperationViewIndex, mir.OperationViewIndexStore, mir.OperationViewSliceCheck, mir.OperationViewSlice, mir.OperationViewLength:
					if options.BrowserF32Bits {
						continue
					}
				case mir.OperationStructConstruct, mir.OperationFieldRead:
					if options.Records || options.BrowserF32Bits {
						continue
					}
				case mir.OperationArrayConstruct, mir.OperationArrayLength, mir.OperationArrayIndexCheck,
					mir.OperationArrayIndex, mir.OperationArrayIndexStore, mir.OperationFieldStore:
					if options.ByteArrays || options.BrowserF32Bits {
						continue
					}
				}
				return fmt.Errorf("%s does not admit %s in %q", label, op.Kind, fn.Name)
			}
		}
	}
	return nil
}

// The host profile already checked every reachable import's scalar types.
func hostDeclarations(functions []mir.ForeignFunction) string {
	lines := []string{}
	for _, f := range functions {
		result, ok := cABIFixedInteger(f.ResultType)
		if !ok {
			result = "void"
		}
		params := []string{}
		for _, t := range f.ParameterTypes {
			name, _ := cABIFixedInteger(t)
			params = append(params, name)
		}
		if len(params) == 0 {
			params = append(params, "void")
		}
		lines = append(lines, fmt.Sprintf("extern %s %s(%s);", result, f.LinkName, strings.Join(params, ", ")))
	}
	slices.Sort(lines)
	return "#include <stdint.h>\n" + strings.Join(lines, "\n") + "\n"
}
