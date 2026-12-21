package workspacecompiler

import (
	"context"
	"slices"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

// CheckEditorModulesContext accepts edits with a stable import graph. A nil source list
// requests a full check. Only facts from returned sources replace cached facts.
func (prepared PreparedWorkspace) CheckEditorModulesContext(ctx context.Context, edited []ModuleSource, local map[ModuleSource]bool, graph *ModuleGraph) (compiler.Result, []ModuleSource, *ModuleGraph, error) {
	input := prepared.input
	// Recheck transitive callers when a private execution cost changes.
	for _, file := range input.Files {
		if file.ExecutionContracts {
			return compiler.Result{}, nil, nil, nil
		}
	}
	owners, err := prepared.workspace.SDKStorageOwners()
	if err != nil || len(edited) == 0 {
		return compiler.Result{}, nil, nil, err
	}
	if graph == nil {
		graph, err = buildModuleGraph(ctx, input)
		if graph == nil {
			return compiler.Result{}, nil, nil, err
		}
	} else if !graph.matches(input) {
		return compiler.Result{}, nil, nil, nil
	}
	affected := make([]bool, len(input.Files))
	for _, source := range edited {
		i, found := graph.sources[source]
		if !found {
			return compiler.Result{}, nil, nil, nil
		}
		affected[i] = !local[source]
	}
	included, err := graph.editorImpact(ctx, input, affected, owners, edited)
	if err != nil {
		return compiler.Result{}, nil, nil, err
	}
	if !slices.Contains(included, false) {
		return compiler.Result{}, nil, nil, nil
	}
	var subset semantic.PackageInput
	var changedFacts []ModuleSource
	usedBindings := make([]bool, len(input.Imports))
	for i, file := range input.Files {
		if !included[i] {
			continue
		}
		if affected[i] {
			changedFacts = append(changedFacts, ModuleSource{file.Package, file.Path})
		}
		subset.Files = append(subset.Files, file)
		for _, item := range file.Module.Imports {
			usedBindings[graph.bindings[moduleKey{file.Package, item.Path}]] = true
		}
	}
	for i, binding := range input.Imports {
		if usedBindings[i] {
			subset.Imports = append(subset.Imports, binding)
		}
	}
	result, err := checkContext(ctx, prepared.workspace, &subset, false)
	if err != nil || !result.Verified {
		return compiler.Result{}, nil, nil, err
	}
	return result, changedFacts, graph, nil
}

// Recheck callers and include their dependencies. A disconnected ordinary
// edit cannot change the specialization plan. When that plan can change,
// preserve its global limits and all SDK storage authority.
func (g *ModuleGraph) editorImpact(ctx context.Context, input semantic.PackageInput, affected []bool, owners []hir.PackageID, edited []ModuleSource) ([]bool, error) {
	if err := expandModules(ctx, affected, g.reverse); err != nil {
		return nil, err
	}
	for _, source := range edited {
		affected[g.sources[source]] = true
	}
	included := slices.Clone(affected)
	if err := expandModules(ctx, included, g.forward); err != nil {
		return nil, err
	}
	var roots []int
	sharedPlan := len(owners) > 0
	for i, file := range input.Files {
		if slices.Contains(owners, file.Package) || fileHasGenericAggregates(file) || fileHasGenericFunctions(file) {
			roots = append(roots, i)
			sharedPlan = sharedPlan || included[i]
		}
	}
	if !sharedPlan {
		return included, nil
	}
	for _, i := range roots {
		affected[i] = true
	}
	if err := expandModules(ctx, affected, g.reverse); err != nil {
		return nil, err
	}
	copy(included, affected)
	return included, expandModules(ctx, included, g.forward)
}
