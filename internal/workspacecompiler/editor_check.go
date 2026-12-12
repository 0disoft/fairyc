package workspacecompiler

import (
	"context"
	"slices"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

type editorModuleKey struct {
	pkg  hir.PackageID
	path string
}

// EditorSource identifies a source file within an exact package instance.
type EditorSource struct {
	Package hir.PackageID
	Path    string
}

// EditorModuleGraph retains only topology, never checked trees or source buffers.
// It is immutable once published with a successful editor check.
type EditorModuleGraph struct {
	sources          map[EditorSource]int
	modules          []string
	imports          []semantic.PackageImport
	bindings         map[editorModuleKey]int
	forward, reverse [][]int
}

func (g *EditorModuleGraph) matches(input semantic.PackageInput) bool {
	if g == nil || len(g.modules) != len(input.Files) || !slices.Equal(g.imports, input.Imports) {
		return false
	}
	for i, file := range input.Files {
		index, ok := g.sources[EditorSource{file.Package, file.Path}]
		if !ok || index != i || g.modules[i] != file.Module.Path || len(g.forward[i]) != len(file.Module.Imports) {
			return false
		}
		for j, item := range file.Module.Imports {
			if g.modules[g.forward[i][j]] != item.Path {
				return false
			}
		}
	}
	return true
}

func buildEditorModuleGraph(ctx context.Context, input semantic.PackageInput) (*EditorModuleGraph, error) {
	paths := make([]string, len(input.Files))
	modules := make(map[editorModuleKey]int, len(input.Files))
	sources := make(map[EditorSource]int, len(input.Files))
	for i, file := range input.Files {
		module := editorModuleKey{file.Package, file.Module.Path}
		source := EditorSource{file.Package, file.Path}
		if _, found := modules[module]; found {
			return nil, nil
		}
		if _, found := sources[source]; found {
			return nil, nil
		}
		paths[i] = module.path
		modules[module], sources[source] = i, i
	}
	bindings := make(map[editorModuleKey]int, len(input.Imports))
	for i, binding := range input.Imports {
		bindings[editorModuleKey{binding.FromPackage, binding.ImportPath}] = i
	}
	forward := make([][]int, len(input.Files))
	reverse := make([][]int, len(input.Files))
	for i, file := range input.Files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, item := range file.Module.Imports {
			bindingIndex, found := bindings[editorModuleKey{file.Package, item.Path}]
			if !found {
				return nil, nil
			}
			binding := input.Imports[bindingIndex]
			provider, found := modules[editorModuleKey{binding.ToPackage, binding.ImportPath}]
			if !found {
				return nil, nil
			}
			forward[i] = append(forward[i], provider)
			reverse[provider] = append(reverse[provider], i)
		}
	}
	return &EditorModuleGraph{sources: sources, modules: paths, imports: slices.Clone(input.Imports),
		bindings: bindings, forward: forward, reverse: reverse}, nil
}

// CheckEditorModulesContext requires unchanged declarations. A nil source list
// requests a full check. Only facts from returned sources replace cached facts.
func (prepared PreparedWorkspace) CheckEditorModulesContext(ctx context.Context, edited []EditorSource, graph *EditorModuleGraph) (compiler.Result, []EditorSource, *EditorModuleGraph, error) {
	input := prepared.input
	owners, err := prepared.workspace.SDKStorageOwners()
	if err != nil || len(edited) == 0 {
		return compiler.Result{}, nil, nil, err
	}
	if graph == nil {
		graph, err = buildEditorModuleGraph(ctx, input)
		if graph == nil {
			return compiler.Result{}, nil, nil, err
		}
	} else if !graph.matches(input) {
		return compiler.Result{}, nil, nil, nil
	}
	// Keep every generic declaration and its potential callers in a single
	// plan. Body edits can add or remove specializations across modules.
	affected := make([]bool, len(input.Files))
	for i, file := range input.Files {
		// Keep storage authority and aggregate specializations in the same
		// check as their callers. Never admit a subset with a reduced SDK.
		if slices.Contains(owners, file.Package) || fileHasGenericAggregates(file) {
			affected[i] = true
			continue
		}
		for _, fn := range file.Module.Functions {
			if len(fn.TypeParameters) != 0 {
				affected[i] = true
				break
			}
		}
	}
	for _, source := range edited {
		i, found := graph.sources[source]
		if !found {
			return compiler.Result{}, nil, nil, nil
		}
		affected[i] = true
	}
	if err := expandEditorModules(ctx, affected, graph.reverse); err != nil {
		return compiler.Result{}, nil, nil, err
	}
	included := slices.Clone(affected)
	if err := expandEditorModules(ctx, included, graph.forward); err != nil {
		return compiler.Result{}, nil, nil, err
	}
	if !slices.Contains(included, false) {
		return compiler.Result{}, nil, nil, nil
	}
	var subset semantic.PackageInput
	var changedFacts []EditorSource
	usedBindings := make([]bool, len(input.Imports))
	for i, file := range input.Files {
		if !included[i] {
			continue
		}
		if affected[i] {
			changedFacts = append(changedFacts, EditorSource{file.Package, file.Path})
		}
		subset.Files = append(subset.Files, file)
		for _, item := range file.Module.Imports {
			usedBindings[graph.bindings[editorModuleKey{file.Package, item.Path}]] = true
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

func expandEditorModules(ctx context.Context, included []bool, edges [][]int) error {
	var pending []int
	for i, selected := range included {
		if selected {
			pending = append(pending, i)
		}
	}
	for len(pending) != 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		module := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, next := range edges[module] {
			if !included[next] {
				included[next] = true
				pending = append(pending, next)
			}
		}
	}
	return nil
}
