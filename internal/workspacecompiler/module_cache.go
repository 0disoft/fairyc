package workspacecompiler

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type moduleKeys map[hir.PackageID]map[string]packagecache.Key

// Only on package misses. Use the resolved module graph, the exact
// source file and checked module. Keep the public and dependency hashes,
// replacing whole-package source identity with the stable coordinate.
func identifyModules(ctx context.Context, w workspaceloader.Workspace, input semantic.PackageInput, live hir.Package, meta []workspaceloader.SemanticPackage, inputs map[hir.PackageID]packagecache.Inputs, inlineLeaves, independentOnly bool) moduleKeys {
	counts := map[hir.PackageID]int{}
	for _, m := range live.Modules {
		if len(m.Functions) > 0 {
			counts[m.Package]++
		}
	}
	coords := map[hir.PackageID]packagegraph.CoordinateID{}
	sources := map[ModuleSource][]byte{}
	for _, p := range meta {
		coords[p.ID] = p.Coordinate
		if p.SourceKind != workspaceloader.SourceKindLocal || counts[p.ID] < 2 {
			continue
		}
		pkg, ok := w.Package(p.Path)
		if !ok {
			continue
		}
		for _, f := range pkg.Sources {
			sources[ModuleSource{p.ID, f.Path}] = f.Bytes
		}
	}
	if len(sources) == 0 {
		return nil
	}
	graph, err := buildModuleGraph(ctx, input)
	if err != nil || graph == nil {
		return nil
	}
	// Re-lower special providers. Their consumers can reuse MIR only when
	// every reachable inline body and closure environment is unchanged.
	seeds := make([][32]byte, len(input.Files))
	special := false
	for _, m := range live.Modules {
		if !requiresFreshBodies(m) {
			continue
		}
		i, ok := graph.sources[ModuleSource{m.Package, m.SourcePath}]
		if !ok || graph.modules[i] != m.Path {
			return nil
		}
		h := sha256.New()
		fmt.Fprintf(h, "%s %q\n", coords[m.Package], m.Path)
		for _, fn := range m.Functions {
			if fn.ClosureTarget != nil {
				// Capture initializers live in the enclosing function.
				if json.NewEncoder(h).Encode(m) != nil {
					return nil
				}
				break
			}
			if fn.InlineBody != "" {
				// Include same-module callees as well as public entry points.
				fmt.Fprintf(h, "%q %s\n", fn.Name, fn.InlineBody)
			}
		}
		copy(seeds[i][:], h.Sum(nil))
		special = true
	}
	impact := seeds
	if special {
		impact = graph.dependencyDigests(ctx, seeds)
		if impact == nil {
			return nil
		}
	}
	keys := moduleKeys{}
	for _, m := range live.Modules {
		if ctx.Err() != nil {
			return nil
		}
		source := ModuleSource{m.Package, m.SourcePath}
		data, ok := sources[source]
		if !ok || len(m.Functions) == 0 {
			continue
		}
		index, ok := graph.sources[source]
		if !ok || graph.modules[index] != m.Path {
			continue
		}
		if independentOnly && impact[index] != [32]byte{} {
			continue
		}
		if seeds[index] != [32]byte{} && (!inlineLeaves || len(graph.forward[index]) != 0 || !inlineLeaf(m)) {
			continue
		}
		base := inputs[m.Package]
		// Replace the package-local inline digest with the module impact below.
		base.InlineBodies = [32]byte{}
		base.Package = packagegraph.InstanceID(coords[m.Package])
		base.Source = packagecontent.Digest(packagecontent.ComputeFileDigest(data))
		key, err := packagecache.Compute(base)
		if err != nil {
			continue
		}
		h := sha256.New()
		fmt.Fprintf(h, "fairyc.module-mir/2 %s %q %x\n", key, m.SourcePath, impact[index])
		for _, next := range graph.forward[index] {
			provider := input.Files[next]
			fmt.Fprintf(h, "%s %q\n", coords[provider.Package], graph.modules[next])
		}
		if json.NewEncoder(h).Encode(m) != nil {
			continue
		}
		var id packagecache.Key
		copy(id[:], h.Sum(nil))
		if keys[m.Package] == nil {
			keys[m.Package] = map[string]packagecache.Key{}
		}
		keys[m.Package][m.SourcePath] = id
	}
	return keys
}

// A provider must still seed its dependents even when its own body can be reused.
func inlineLeaf(m hir.Module) bool {
	if len(m.ForeignFunctions)+len(m.Resources) != 0 {
		return false
	}
	for _, fn := range m.Functions {
		if fn.InlineBody == "" || fn.ClosureTarget != nil {
			return false
		}
	}
	return len(m.Functions) > 0
}

func reusableModules(live hir.Package) bool {
	if len(live.StateLayouts)+len(live.StateTransactions) != 0 {
		return false
	}
	for _, m := range live.Modules {
		if requiresFreshBodies(m) {
			return false
		}
	}
	return true
}

func requiresFreshBodies(m hir.Module) bool {
	for _, f := range m.Functions {
		if f.InlineBody != "" || f.ClosureTarget != nil {
			return true
		}
	}
	return false
}

func hasClosureTargets(live hir.Package) bool {
	for _, m := range live.Modules {
		for _, fn := range m.Functions {
			if fn.ClosureTarget != nil {
				return true
			}
		}
	}
	return false
}
