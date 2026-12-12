package workspacecompiler

import (
	"context"
	"crypto/sha256"
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

type moduleKey struct {
	pkg  hir.PackageID
	path string
}

// ModuleSource identifies a source file within an exact package instance.
type ModuleSource struct {
	Package hir.PackageID
	Path    string
}

// ModuleGraph retains only topology, never checked trees or source buffers.
// Both persistent builds and editor checks use the resolved package bindings.
type ModuleGraph struct {
	sources          map[ModuleSource]int
	modules          []string
	imports          []semantic.PackageImport
	bindings         map[moduleKey]int
	forward, reverse [][]int
}

func (g *ModuleGraph) matches(input semantic.PackageInput) bool {
	if g == nil || len(g.modules) != len(input.Files) || !slices.Equal(g.imports, input.Imports) {
		return false
	}
	for i, file := range input.Files {
		index, ok := g.sources[ModuleSource{file.Package, file.Path}]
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

func buildModuleGraph(ctx context.Context, input semantic.PackageInput) (*ModuleGraph, error) {
	paths := make([]string, len(input.Files))
	modules := make(map[moduleKey]int, len(input.Files))
	sources := make(map[ModuleSource]int, len(input.Files))
	for i, file := range input.Files {
		module := moduleKey{file.Package, file.Module.Path}
		source := ModuleSource{file.Package, file.Path}
		if _, found := modules[module]; found {
			return nil, nil
		}
		if _, found := sources[source]; found {
			return nil, nil
		}
		paths[i] = module.path
		modules[module], sources[source] = i, i
	}
	bindings := make(map[moduleKey]int, len(input.Imports))
	for i, binding := range input.Imports {
		key := moduleKey{binding.FromPackage, binding.ImportPath}
		if _, exists := bindings[key]; exists {
			return nil, nil
		}
		bindings[key] = i
	}
	forward := make([][]int, len(input.Files))
	reverse := make([][]int, len(input.Files))
	for i, file := range input.Files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, item := range file.Module.Imports {
			bindingIndex, found := bindings[moduleKey{file.Package, item.Path}]
			if !found {
				return nil, nil
			}
			binding := input.Imports[bindingIndex]
			provider, found := modules[moduleKey{binding.ToPackage, binding.ImportPath}]
			if !found {
				return nil, nil
			}
			forward[i] = append(forward[i], provider)
			reverse[provider] = append(reverse[provider], i)
		}
	}
	return &ModuleGraph{sources: sources, modules: paths, imports: slices.Clone(input.Imports),
		bindings: bindings, forward: forward, reverse: reverse}, nil
}

func expandModules(ctx context.Context, included []bool, edges [][]int) error {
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

// dependencyDigests folds selected input identities through resolved imports
// in declaration order. Zero denotes an independent module. A cycle or
// cancellation cannot produce a usable partial set of fingerprints.
func (g *ModuleGraph) dependencyDigests(ctx context.Context, seeds [][32]byte) [][32]byte {
	remaining := make([]int, len(g.modules))
	var ready []int
	for i, edges := range g.forward {
		remaining[i] = len(edges)
		if len(edges) == 0 {
			ready = append(ready, i)
		}
	}
	result := slices.Clone(seeds)
	for n := 0; n < len(ready); n++ {
		if ctx.Err() != nil {
			return nil
		}
		i := ready[n]
		for _, provider := range g.forward[i] {
			if result[provider] == [32]byte{} {
				continue
			}
			var pair [64]byte
			copy(pair[:32], result[i][:])
			copy(pair[32:], result[provider][:])
			result[i] = sha256.Sum256(pair[:])
		}
		for _, caller := range g.reverse[i] {
			remaining[caller]--
			if remaining[caller] == 0 {
				ready = append(ready, caller)
			}
		}
	}
	if len(ready) != len(g.modules) {
		return nil
	}
	return result
}
