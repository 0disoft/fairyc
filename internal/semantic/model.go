// Package semantic resolves names and creates typed HIR for the implemented Stage 0 subset.
package semantic

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/closureprep"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

// Phase is one ordered semantic analysis boundary.
type Phase string

const (
	PhaseNone    Phase = ""
	PhaseResolve Phase = "resolve"
	PhaseType    Phase = "type"
	PhaseFlow    Phase = "flow"
)

// File is one syntax-clean AST with its source-root-relative identity.
type File struct {
	ExecutionContracts bool               `json:"-"`
	Entries            *map[string]string `json:"-"`
	StrictOwnership    bool               `json:"-"`
	BundledSDK         bool               `json:"-"`
	// Test is loader/harness-owned admission, never inferred from a source path.
	Test    bool `json:"-"`
	Package hir.PackageID
	Path    string
	Module  *ast.Module
}

// PackageImport binds one source import path from a resolved package instance to its exact direct
// provider instance. It is build input, not source syntax or a public package manifest field.
type PackageImport struct {
	FromPackage hir.PackageID
	ImportPath  string
	ToPackage   hir.PackageID
}

// PackageInput is one already-resolved, source-acquired semantic compilation input.
type PackageInput struct {
	Files   []File
	Imports []PackageImport
}

type packageImportKey struct {
	packageID hir.PackageID
	path      string
}

// Result contains observable semantic facts and build-local typed HIR.
type Result struct {
	// Set by the compiler coordinator when source templates were expanded or
	// removed. Consumers cannot recover those declarations from ordinary HIR.
	RequiresGenericProvenance bool `json:"-"`
	// SelectorResolutions records checked labels and member uses outside the path-resolution contract.
	SelectorResolutions []Resolution      `json:"-"`
	NominalTypes        []NominalTypeFact `json:"-"`
	HIR                 hir.Package
	CompletedThrough    Phase
	FailedPhase         Phase
	Diagnostics         []Diagnostic
	Resolutions         []Resolution
	Types               []TypeFact
	Borrows             []BorrowFact
	RegionOrigins       []RegionOriginFact
	ResultHandling      []ResultHandlingFact
	Effects             []EffectFact
	FFIPaths            []FFIPath            `json:"-"`
	OwnershipUses       []OwnershipUse       `json:"-"`
	ParentCalls         map[ParentCall][]int `json:"-"`
	ResourceStates      []ResourceStateFact  // Populated only by AnalyzeWithResourceStates.
	Constants           []ConstantFact
	Unsupported         []Unsupported
}

// ConstantFact retains one private module constant without adding an executable HIR declaration.
type ConstantFact struct {
	Package     hir.PackageID
	Module      string
	Name        string
	Declaration hir.Span
	Type        hir.Type
	Value       string
	Span        hir.Span
}

// Diagnostic is one semantic rejection with role-labelled related source spans.
type Diagnostic struct {
	ExecutionViolation string `json:"-"`
	Code               string
	Primary            hir.Span
	Related            []RelatedSpan
	// Names enrich E1101 and E1110 without changing the structured fields.
	DependentName  string       `json:"-"`
	MissingEffects []hir.Effect `json:"-"`
	ResourceName   string       `json:"-"`
	// ExpectedType and ActualType describe direct-call and named-struct field-store mismatches.
	// Canonical package qualifiers are build-local, not compatibility identities.
	ExpectedType hir.Type
	ActualType   hir.Type
}

// RelatedSpan explains another source location involved in a diagnostic.
type RelatedSpan struct {
	Role string
	Span hir.Span
}

// Resolution records a path use and its resolved declaration coordinate.
type Resolution struct {
	Use    hir.Span
	Target SymbolCoordinate
}

// SymbolCoordinate is fixture-facing declaration identity within one compilation. Package is a
// build-local discriminator and must not be serialized as a compatibility fact.
type SymbolCoordinate struct {
	Package     hir.PackageID
	Module      string
	Name        string
	Kind        string
	Declaration hir.Span
}

// TypeFact records one canonical type at a source expression or declaration span.
type TypeFact struct {
	Expression    hir.Span
	CanonicalType hir.Type
}

// EffectFact records one callable's canonical declared source-effect set.
type EffectFact struct {
	Declaration hir.Span
	Effects     []hir.Effect
}

// BorrowFact records the hidden origin and local lifetime of one safe borrow.
type BorrowFact struct {
	// Function disambiguates specializations sharing original source coordinates.
	// It is build-local and never belongs to a serialized semantic contract.
	Function hir.SymbolID `json:"-"`
	Borrow   hir.Span
	Kind     string
	Origin   string
	LastUse  *hir.Span
	Escapes  bool
}

// RegionOriginFact records one compiler-known allocation and its hidden lexical origin.
type RegionOriginFact struct {
	Operation  string
	Allocation hir.Span
	Origin     string
	LastUse    *hir.Span
	Escapes    bool
}

// ResultHandlingFact records one source-visible handling decision for a must-use Result.
type ResultHandlingFact struct {
	Expression      hir.Span
	Mode            string
	ResultType      string
	SuccessType     string
	ErrorType       string
	EvaluationCount int
}

// ResourceState is the source-visible ownership state of one complete resource root.
type ResourceState string

const (
	ResourceLive      ResourceState = "Live"
	ResourceDead      ResourceState = "Dead"
	ResourceMaybeLive ResourceState = "MaybeLive"
)

// ResourceStateFact samples one binding immediately before or after a source span.
type ResourceStateFact struct {
	Binding            hir.Span
	At                 hir.Span
	Observation        string
	State              ResourceState
	CleanupObligations *int
}

// Unsupported identifies syntax outside the deliberately narrow implemented semantic subset.
type Unsupported struct {
	// Multiple obligations can share one call or cleanup body span.
	FFIName string `json:"-"`
	Feature string
	Span    hir.Span
}

// Analyze resolves every file before creating type facts or HIR.
func Analyze(files []File) Result {
	result, _ := AnalyzeContext(context.Background(), files)
	return result
}

// AnalyzeWithResourceStates enables exhaustive before/after observations for
// the resource fixture harness. Ordinary compilation performs the same ownership
// checks without retaining the resources-times-expressions observation stream.
func AnalyzeWithResourceStates(files []File) Result {
	result, _ := analyzeContextWithOptions(context.Background(), files, nil, nil, nil, analysisOptions{resourceStates: true})
	return result
}

func AnalyzeContext(ctx context.Context, files []File) (Result, error) {
	return analyzeContext(ctx, files, nil, nil, nil)
}

// AnalyzePackages resolves an already-resolved multi-package input without choosing a public
// manifest, lockfile, solver, source acquisition, or PackageInstanceId encoding.
func AnalyzePackages(input PackageInput) (Result, error) {
	return AnalyzePackagesContext(context.Background(), input)
}

func AnalyzePackagesContext(ctx context.Context, input PackageInput) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	bindings, err := validatePackageInput(input)
	if err != nil {
		return Result{}, err
	}
	return analyzeContext(ctx, input.Files, bindings, nil, nil)
}

func analyze(files []File, bindings map[packageImportKey]hir.PackageID) Result {
	return analyzeBoundNominals(files, bindings, nil)
}

func analyzeBoundNominals(files []File, bindings map[packageImportKey]hir.PackageID, nominals map[string]NominalTypeBinding) Result {
	return analyzeBoundNominalsWithVectorCandidate(files, bindings, nominals, nil)
}

func analyzeBoundNominalsWithVectorCandidate(files []File, bindings map[packageImportKey]hir.PackageID, nominals map[string]NominalTypeBinding, vectorTypes map[vectorTypeKey]bool) Result {
	result, _ := analyzeContext(context.Background(), files, bindings, nominals, vectorTypes)
	return result
}

func analyzeContext(ctx context.Context, files []File, bindings map[packageImportKey]hir.PackageID, nominals map[string]NominalTypeBinding, vectorTypes map[vectorTypeKey]bool) (Result, error) {
	return analyzeContextWithOptions(ctx, files, bindings, nominals, vectorTypes, analysisOptions{})
}

func analyzeContextWithOptions(ctx context.Context, files []File, bindings map[packageImportKey]hir.PackageID, nominals map[string]NominalTypeBinding, vectorTypes map[vectorTypeKey]bool, options analysisOptions) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	result := analyzeWithContextOptions(ctx, files, bindings, nominals, vectorTypes, options)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return result, nil
}

func analyzeWithContext(ctx context.Context, files []File, bindings map[packageImportKey]hir.PackageID, nominals map[string]NominalTypeBinding, vectorTypes map[vectorTypeKey]bool) Result {
	return analyzeWithContextOptions(ctx, files, bindings, nominals, vectorTypes, analysisOptions{})
}

func analyzeWithContextOptions(ctx context.Context, files []File, bindings map[packageImportKey]hir.PackageID, nominals map[string]NominalTypeBinding, vectorTypes map[vectorTypeKey]bool, options analysisOptions) Result {

	ordered := cloneResourceAbilityInputs(files)
	for i := range ordered {
		module, err := closureprep.Prepare(ordered[i].Module)
		if err != nil {
			var span hir.Span
			span.Package = ordered[i].Package
			span.Source = ordered[i].Path
			if e, ok := err.(*closureprep.Error); ok {
				span.StartByte = e.Span.StartByte
				span.EndByte = e.Span.EndByte
			}
			return Result{Unsupported: []Unsupported{{Feature: err.Error(), Span: span}}}
		}
		ordered[i].Module = module
	}
	slices.SortFunc(ordered, func(a, b File) int {
		if byPackage := cmp.Compare(a.Package, b.Package); byPackage != 0 {
			return byPackage
		}
		return cmp.Compare(a.Path, b.Path)
	})
	testDiagnostics := TestDeclarationDiagnostics(ordered)
	for index := range ordered {
		ordered[index].Path = hir.QualifiedSourcePath(ordered[index].Package, ordered[index].Path)
	}
	analyzer := newAnalyzer(ordered, bindings)
	analyzer.ctx = ctx
	analyzer.observeFFI, _ = ctx.Value(ffiPathKey{}).(bool)
	strict := false
	for _, f := range ordered {
		strict = strict || f.StrictOwnership
	}
	analyzer.observeFFI = analyzer.observeFFI || strict
	analyzer.observeOwnership, _ = ctx.Value(ownershipKey{}).(bool)
	analyzer.dynamicStateCodecs = options.dynamicStateCodecs
	analyzer.observeResourceStates = options.resourceStates
	analyzer.borrowWorkLimit = options.borrowWorkLimit
	analyzer.resultWorkLimit = options.resultWorkLimit
	if options.reportLimit > 0 {
		analyzer.diagnosticBudget = newDiagnosticBudget(options.reportLimit)
	}
	analyzer.nominalBindings = nominals
	analyzer.vectorForTypes = vectorTypes
	for _, testDiagnostic := range testDiagnostics {
		analyzer.addDiagnosticRecord(testDiagnostic)
		if analyzer.diagnosticBudget.exhausted {
			break
		}
	}
	if len(analyzer.diagnostics) == 0 {
		analyzer.resolve()
	}
	if len(analyzer.diagnostics) > 0 {
		analyzer.finish()
		return Result{
			FailedPhase: PhaseResolve,
			Diagnostics: analyzer.diagnostics,
			Resolutions: analyzer.resolutions,
			Unsupported: analyzer.unsupported,
		}
	}
	if ctx.Err() != nil {
		return Result{}
	}
	result := analyzer.typeCheck()
	for _, file := range ordered {
		if file.Module != nil && target.USize(target.ID(file.Module.TargetID)).Bits == 32 {
			result.HIR.USizeBits = 32
			break
		}
	}
	if len(analyzer.diagnostics) == 0 && len(analyzer.unsupported) == 0 {
		analyzer.flowCheck()
		analyzer.publishOrigins(&result.HIR)
		if strict && len(analyzer.diagnostics) == 0 && len(analyzer.unsupported) == 0 {
			analyzer.checkPublicContracts(&result.HIR, ordered)
		}
	}
	if ctx.Err() != nil {
		return Result{}
	}
	analyzer.finish()
	result.Diagnostics = analyzer.diagnostics
	result.Resolutions = analyzer.resolutions
	result.SelectorResolutions = analyzer.selectorResolutions
	result.Types = analyzer.types
	result.Borrows = analyzer.borrows
	result.RegionOrigins = analyzer.regionOrigins
	result.ResultHandling = analyzer.resultHandling
	result.Effects = analyzer.effectFacts
	result.ResourceStates = analyzer.resourceStates
	slices.SortFunc(analyzer.ownershipUses, func(l, r OwnershipUse) int {
		if n := compareSpan(l.At, r.At); n != 0 {
			return n
		}
		return compareSpan(l.Declaration, r.Declaration)
	})
	result.OwnershipUses = analyzer.ownershipUses
	result.ParentCalls = analyzer.parentCalls
	result.FFIPaths = analyzer.ffiPaths
	result.Constants = analyzer.constantFacts
	result.Unsupported = analyzer.unsupported
	if len(result.Diagnostics) > 0 {
		if analyzer.flowStarted {
			result.CompletedThrough = PhaseType
			result.FailedPhase = PhaseFlow
		} else {
			result.CompletedThrough = PhaseResolve
			result.FailedPhase = PhaseType
		}
	} else if len(result.Unsupported) == 0 {
		result.CompletedThrough = PhaseFlow
		result.NominalTypes = analyzer.visibleNominalTypes()
	} else if analyzer.flowStarted {
		result.CompletedThrough = PhaseType
	} else {
		result.CompletedThrough = PhaseResolve
	}
	return result
}

func validatePackageInput(input PackageInput) (map[packageImportKey]hir.PackageID, error) {
	packages := make(map[hir.PackageID]struct{})
	usedImports := make(map[packageImportKey]struct{})
	sourcePaths := make(map[packageImportKey]struct{})
	for _, file := range input.Files {
		packages[file.Package] = struct{}{}
		sourceKey := packageImportKey{packageID: file.Package, path: file.Path}
		if _, duplicate := sourcePaths[sourceKey]; duplicate {
			return nil, fmt.Errorf("package %d source path %q is present more than once", file.Package, file.Path)
		}
		sourcePaths[sourceKey] = struct{}{}
		if file.Module == nil {
			return nil, fmt.Errorf("package %d source path %q has no syntax-clean module", file.Package, file.Path)
		}
		for _, imported := range file.Module.Imports {
			usedImports[packageImportKey{packageID: file.Package, path: imported.Path}] = struct{}{}
		}
	}
	bindings := make(map[packageImportKey]hir.PackageID, len(input.Imports))
	for _, binding := range input.Imports {
		if _, found := packages[binding.FromPackage]; !found {
			return nil, fmt.Errorf("package import source %d is not present", binding.FromPackage)
		}
		if _, found := packages[binding.ToPackage]; !found {
			return nil, fmt.Errorf("package import target %d is not present", binding.ToPackage)
		}
		if !validModulePath(binding.ImportPath) {
			return nil, fmt.Errorf("package import path %q is invalid", binding.ImportPath)
		}
		key := packageImportKey{packageID: binding.FromPackage, path: binding.ImportPath}
		if _, duplicate := bindings[key]; duplicate {
			return nil, fmt.Errorf("package import from %d for %q is bound more than once", binding.FromPackage, binding.ImportPath)
		}
		if _, used := usedImports[key]; !used {
			return nil, fmt.Errorf("package import from %d for %q has no source use", binding.FromPackage, binding.ImportPath)
		}
		bindings[key] = binding.ToPackage
	}
	for key := range usedImports {
		if _, found := bindings[key]; !found {
			return nil, fmt.Errorf("package import from %d for %q has no resolved binding", key.packageID, key.path)
		}
	}
	return bindings, nil
}

func validModulePath(value string) bool {
	segments := strings.Split(value, "::")
	if len(segments) == 0 {
		return false
	}
	for _, segment := range segments {
		if !source.ValidIdentifier(segment) {
			return false
		}
	}
	return true
}

func (a *analyzer) finish() {
	for index := range a.diagnostics {
		slices.SortFunc(a.diagnostics[index].Related, compareRelated)
	}
	slices.SortFunc(a.diagnostics, compareDiagnostic)
	a.diagnostics = slices.CompactFunc(a.diagnostics, func(left, right Diagnostic) bool {
		return compareDiagnostic(left, right) == 0 && slices.EqualFunc(left.Related, right.Related, func(a, b RelatedSpan) bool {
			return compareRelated(a, b) == 0
		})
	})
	slices.SortFunc(a.resolutions, func(left, right Resolution) int {
		return compareSpan(left.Use, right.Use)
	})
	slices.SortFunc(a.selectorResolutions, func(left, right Resolution) int {
		return compareSpan(left.Use, right.Use)
	})
	a.selectorResolutions = slices.Compact(a.selectorResolutions)
	slices.SortFunc(a.types, func(left, right TypeFact) int {
		if n := compareSpan(left.Expression, right.Expression); n != 0 {
			return n
		}
		return strings.Compare(left.CanonicalType.String(), right.CanonicalType.String())
	})
	slices.SortFunc(a.borrows, func(left, right BorrowFact) int {
		if n := compareSpan(left.Borrow, right.Borrow); n != 0 {
			return n
		}
		return cmp.Compare(left.Origin, right.Origin)
	})
	slices.SortFunc(a.effectFacts, func(left, right EffectFact) int {
		return compareSpan(left.Declaration, right.Declaration)
	})
	slices.SortFunc(a.regionOrigins, func(left, right RegionOriginFact) int {
		if n := compareSpan(left.Allocation, right.Allocation); n != 0 {
			return n
		}
		return cmp.Compare(left.Origin, right.Origin)
	})
	a.regionOrigins = slices.CompactFunc(a.regionOrigins, func(left, right RegionOriginFact) bool {
		return compareSpan(left.Allocation, right.Allocation) == 0 && left.Operation == right.Operation && left.Origin == right.Origin && left.Escapes == right.Escapes && optionalSpanEqual(left.LastUse, right.LastUse)
	})
	slices.SortFunc(a.resultHandling, func(left, right ResultHandlingFact) int {
		if n := compareSpan(left.Expression, right.Expression); n != 0 {
			return n
		}
		return cmp.Compare(left.Mode, right.Mode)
	})
	a.resultHandling = slices.CompactFunc(a.resultHandling, func(left, right ResultHandlingFact) bool {
		return compareSpan(left.Expression, right.Expression) == 0 && left.Mode == right.Mode && left.ResultType == right.ResultType && left.SuccessType == right.SuccessType && left.ErrorType == right.ErrorType && left.EvaluationCount == right.EvaluationCount
	})
	slices.SortFunc(a.resourceStates, func(left, right ResourceStateFact) int {
		if n := compareSpan(left.Binding, right.Binding); n != 0 {
			return n
		}
		if n := compareSpan(left.At, right.At); n != 0 {
			return n
		}
		return cmp.Compare(left.Observation, right.Observation)
	})
	slices.SortFunc(a.constantFacts, func(left, right ConstantFact) int {
		return compareSpan(left.Declaration, right.Declaration)
	})
	a.resourceStates = slices.CompactFunc(a.resourceStates, func(left, right ResourceStateFact) bool {
		return compareSpan(left.Binding, right.Binding) == 0 && compareSpan(left.At, right.At) == 0 &&
			left.Observation == right.Observation && left.State == right.State && obligationsEqual(left.CleanupObligations, right.CleanupObligations)
	})
	a.types = slices.CompactFunc(a.types, func(left, right TypeFact) bool {
		return compareSpan(left.Expression, right.Expression) == 0 && left.CanonicalType == right.CanonicalType
	})
	slices.SortFunc(a.unsupported, func(left, right Unsupported) int {
		if n := compareSpan(left.Span, right.Span); n != 0 {
			return n
		}
		return cmp.Compare(left.Feature, right.Feature)
	})
	a.unsupported = slices.CompactFunc(a.unsupported, func(left, right Unsupported) bool {
		return compareSpan(left.Span, right.Span) == 0 && left.Feature == right.Feature
	})
}

func optionalSpanEqual(left, right *hir.Span) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return compareSpan(*left, *right) == 0
}

func obligationsEqual(left, right *int) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func compareDiagnostic(left, right Diagnostic) int {
	if n := compareSpan(left.Primary, right.Primary); n != 0 {
		return n
	}
	return cmp.Compare(left.Code, right.Code)
}

func compareRelated(left, right RelatedSpan) int {
	if n := cmp.Compare(left.Role, right.Role); n != 0 {
		return n
	}
	return compareSpan(left.Span, right.Span)
}

func compareSpan(left, right hir.Span) int {
	if n := cmp.Compare(left.Package, right.Package); n != 0 {
		return n
	}
	if n := cmp.Compare(left.Source, right.Source); n != 0 {
		return n
	}
	if n := cmp.Compare(left.StartByte, right.StartByte); n != 0 {
		return n
	}
	return cmp.Compare(left.EndByte, right.EndByte)
}
