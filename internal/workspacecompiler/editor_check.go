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

// CheckEditorModulesContext checks the edited modules, their importers, and
// the dependencies needed by that group. The caller must first establish that
// no declarations changed. A nil source list requests a whole-workspace check.
// Only facts from the returned sources replace cached facts.
func (prepared PreparedWorkspace) CheckEditorModulesContext(ctx context.Context, edited []EditorSource) (compiler.Result, []EditorSource, error) {
	input := prepared.input
	owners, err := prepared.workspace.SDKStorageOwners()
	if err != nil || len(edited) == 0 || classifySource(input, len(owners) != 0) != sourceOrdinary {
		return compiler.Result{}, nil, err
	}
	modules := make(map[editorModuleKey]int, len(input.Files))
	sources := make(map[EditorSource]int, len(input.Files))
	for i, file := range input.Files {
		module := editorModuleKey{file.Package, file.Module.Path}
		source := EditorSource{file.Package, file.Path}
		if _, found := modules[module]; found {
			return compiler.Result{}, nil, nil
		}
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
			return compiler.Result{}, nil, err
		}
		for _, item := range file.Module.Imports {
			bindingIndex, found := bindings[editorModuleKey{file.Package, item.Path}]
			if !found {
				return compiler.Result{}, nil, nil
			}
			binding := input.Imports[bindingIndex]
			provider, found := modules[editorModuleKey{binding.ToPackage, binding.ImportPath}]
			if !found {
				return compiler.Result{}, nil, nil
			}
			forward[i] = append(forward[i], provider)
			reverse[provider] = append(reverse[provider], i)
		}
	}
	affected := make([]bool, len(input.Files))
	for _, source := range edited {
		i, found := sources[source]
		if !found {
			return compiler.Result{}, nil, nil
		}
		affected[i] = true
	}
	if err := expandEditorModules(ctx, affected, reverse); err != nil {
		return compiler.Result{}, nil, err
	}
	included := slices.Clone(affected)
	if err := expandEditorModules(ctx, included, forward); err != nil {
		return compiler.Result{}, nil, err
	}
	if !slices.Contains(included, false) {
		return compiler.Result{}, nil, nil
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
			usedBindings[bindings[editorModuleKey{file.Package, item.Path}]] = true
		}
	}
	for i, binding := range input.Imports {
		if usedBindings[i] {
			subset.Imports = append(subset.Imports, binding)
		}
	}
	result, err := compiler.CheckPackagesContext(ctx, subset)
	if err != nil || !result.Verified {
		return compiler.Result{}, nil, err
	}
	return result, changedFacts, nil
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
