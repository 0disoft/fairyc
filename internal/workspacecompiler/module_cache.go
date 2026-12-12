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

// Only on package misses. Use the editor's resolved import graph, the exact
// source file and checked module. Keep the public and dependency hashes,
// replacing whole-package source identity with the stable coordinate.
func identifyModules(ctx context.Context, w workspaceloader.Workspace, input semantic.PackageInput, live hir.Package, meta []workspaceloader.SemanticPackage, inputs map[hir.PackageID]packagecache.Inputs) moduleKeys {
	counts := map[hir.PackageID]int{}
	for _, m := range live.Modules {
		if len(m.Functions) > 0 {
			counts[m.Package]++
		}
	}
	coords := map[hir.PackageID]packagegraph.CoordinateID{}
	sources := map[EditorSource][]byte{}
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
			sources[EditorSource{p.ID, f.Path}] = f.Bytes
		}
	}
	if len(sources) == 0 {
		return nil
	}
	graph, err := buildEditorModuleGraph(ctx, input)
	if err != nil || graph == nil {
		return nil
	}
	// Inline expansion and closure captures need current bodies. Exclude
	// their entire reverse import closure, including transitive consumers.
	blocked := make([]bool, len(input.Files))
	for _, m := range live.Modules {
		if !requiresFreshBodies(m) {
			continue
		}
		i, ok := graph.sources[EditorSource{m.Package, m.SourcePath}]
		if !ok || graph.modules[i] != m.Path {
			return nil
		}
		blocked[i] = true
	}
	if expandEditorModules(ctx, blocked, graph.reverse) != nil {
		return nil
	}
	keys := moduleKeys{}
	for _, m := range live.Modules {
		if ctx.Err() != nil {
			return nil
		}
		source := EditorSource{m.Package, m.SourcePath}
		data, ok := sources[source]
		if !ok || len(m.Functions) == 0 {
			continue
		}
		index, ok := graph.sources[source]
		if !ok || blocked[index] || graph.modules[index] != m.Path {
			continue
		}
		base := inputs[m.Package]
		// No inline provider is reachable from an eligible module.
		base.InlineBodies = [32]byte{}
		base.Package = packagegraph.InstanceID(coords[m.Package])
		base.Source = packagecontent.Digest(packagecontent.ComputeFileDigest(data))
		key, err := packagecache.Compute(base)
		if err != nil {
			continue
		}
		h := sha256.New()
		fmt.Fprintf(h, "fairyc.module-mir/1 %s %q\n", key, m.SourcePath)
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
