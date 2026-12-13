package workspacecompiler

import (
	"context"
	"iter"
	"slices"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/genericplan"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// PreparedWorkspace binds the semantic input to the workspace that produced it.
// A caller can share this snapshot across a cached check and its fallback.
type PreparedWorkspace struct {
	workspace workspaceloader.Workspace
	input     semantic.PackageInput
}

func Prepare(workspace workspaceloader.Workspace) (PreparedWorkspace, error) {
	input, err := workspace.SemanticInput()
	return PreparedWorkspace{workspace: workspace, input: input}, err
}

// PrepareForEditor builds the input and its source mapping from one resolved
// overlay snapshot so editor and compiler use the same disposable owners.
func PrepareForEditor(workspace workspaceloader.Workspace) (PreparedWorkspace, []workspaceloader.SemanticSourcePackage, error) {
	input, sources, err := workspace.SemanticInputWithSources()
	return PreparedWorkspace{workspace: workspace, input: input}, sources, err
}

func (prepared PreparedWorkspace) Imports() iter.Seq[semantic.PackageImport] {
	return slices.Values(prepared.input.Imports)
}

func (prepared PreparedWorkspace) Workspace() workspaceloader.Workspace { return prepared.workspace }

func (prepared PreparedWorkspace) SourceFileCount() int { return len(prepared.input.Files) }

func (prepared PreparedWorkspace) Check() (compiler.Result, error) {
	return prepared.CheckContext(context.Background())
}

func (prepared PreparedWorkspace) CheckContext(ctx context.Context) (compiler.Result, error) {
	return checkContext(ctx, prepared.workspace, &prepared.input, false)
}

// Check compiles the current resolved workspace without reading or writing an
// artifact cache. Source input and generic ownership come from the same loaded
// workspace; callers cannot supply a disconnected coordinate map. Stable workspace
// commands share this entry point for ordinary source and scalar generic calls.
func Check(workspace workspaceloader.Workspace) (compiler.Result, error) {
	return CheckContext(context.Background(), workspace)
}

func CheckContext(ctx context.Context, workspace workspaceloader.Workspace) (result compiler.Result, err error) {
	return checkContext(ctx, workspace, nil, false)
}

// CheckGeneric retains original aggregate declarations for compiler-private
// consumers, while deriving SDK storage authority from the loaded workspace.
func CheckGeneric(workspace workspaceloader.Workspace) (compiler.Result, error) {
	return CheckGenericContext(context.Background(), workspace)
}

func CheckGenericContext(ctx context.Context, workspace workspaceloader.Workspace) (compiler.Result, error) {
	return checkContext(ctx, workspace, nil, true)
}

func checkContext(ctx context.Context, workspace workspaceloader.Workspace, prepared *semantic.PackageInput, generic bool) (result compiler.Result, err error) {
	if err := ctx.Err(); err != nil {
		return compiler.Result{}, &compiler.Error{Stage: compiler.StageSemantic, Cause: err}
	}
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			result, err = compiler.Result{}, &compiler.Error{Stage: compiler.StageSemantic, Cause: canceled}
		}
	}()
	if prepared == nil {
		input, err := workspace.SemanticInput()
		if err != nil {
			return compiler.Result{}, err
		}
		prepared = &input
	}
	input := *prepared
	owners, err := workspace.SDKStorageOwners()
	if err != nil {
		return compiler.Result{}, err
	}
	if !generic && v2Aggregates(input) {
		generic = true
	}
	if !generic {
		switch classifySource(input, len(owners) != 0) {
		case sourceOrdinary, sourceUnsupportedAggregates:
			return compiler.CheckPackagesContext(ctx, input)
		}
	}
	policy := admission.Policy[hir.PackageID]{}
	if len(owners) != 0 {
		policy = admission.Policy[hir.PackageID]{Capabilities: sdkStorageCapabilities(), StorageOwners: owners, ScalarAggregates: generic}
	}
	coordinates, err := workspace.PackageCoordinates()
	if err != nil {
		return compiler.Result{}, err
	}
	compiled, _, err := compiler.CheckWithPolicyContext(ctx, input, coordinates, genericplan.DefaultPlanLimits(), policy)
	return compiled, err
}

type sourceMode uint8

const (
	sourceOrdinary sourceMode = iota
	sourceGeneric
	sourceSDKStorage
	sourceUnsupportedAggregates
)

func classifySource(input semantic.PackageInput, sdkStorage bool) sourceMode {
	switch {
	case sdkStorage:
		return sourceSDKStorage
	case v2Aggregates(input):
		return sourceGeneric
	case hasGenericAggregates(input):
		return sourceUnsupportedAggregates
	case hasGenericDeclarations(input):
		return sourceGeneric
	default:
		return sourceOrdinary
	}
}

// Only language 22 explicitly opts user aggregate templates into specialization.
func v2Aggregates(input semantic.PackageInput) bool {
	for _, f := range input.Files {
		if f.Module.V2 && fileHasGenericAggregates(f) {
			return true
		}
	}
	return false
}

// Stable source admission stays separate from compiler-private aggregate
// interfaces until cache and Atlas transport have their own promotion evidence.
func hasGenericAggregates(input semantic.PackageInput) bool {
	for _, file := range input.Files {
		if fileHasGenericAggregates(file) {
			return true
		}
	}
	return false
}

func fileHasGenericAggregates(file semantic.File) bool {
	for _, declaration := range file.Module.Structs {
		if len(declaration.TypeParameters) != 0 {
			return true
		}
	}
	for _, declaration := range file.Module.Resources {
		if len(declaration.TypeParameters) != 0 {
			return true
		}
	}
	return false
}

func hasGenericDeclarations(input semantic.PackageInput) bool {
	for _, file := range input.Files {
		if fileHasGenericFunctions(file) {
			return true
		}
	}
	return false
}

func fileHasGenericFunctions(file semantic.File) bool {
	for _, function := range file.Module.Functions {
		if len(function.TypeParameters) != 0 {
			return true
		}
	}
	return false
}
