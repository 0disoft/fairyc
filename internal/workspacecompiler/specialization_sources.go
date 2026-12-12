package workspacecompiler

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type templateSources map[hir.PackageID]map[string]packagecontent.Digest

// A local template's body can depend on other modules. Retain the exact
// defining source and its transitive imports, including their coordinates.
// Missing inputs leave the original package-wide specialization key intact.
func specializationSources(ctx context.Context, w workspaceloader.Workspace, input semantic.PackageInput, meta []workspaceloader.SemanticPackage, live hir.Package) templateSources {
	eligible := map[hir.PackageID]bool{}
	packages := make(map[string]*workspaceloader.Package, len(w.Packages))
	for i := range w.Packages {
		p := &w.Packages[i]
		packages[p.Path] = p
	}
	for _, owner := range meta {
		pkg := packages[owner.Path]
		if pkg == nil {
			return nil
		}
		if owner.SourceKind == workspaceloader.SourceKindLocal && len(pkg.Sources) > 1 {
			eligible[owner.ID] = true
		}
	}
	if len(eligible) == 0 {
		return nil
	}
	graph, err := buildModuleGraph(ctx, input)
	if err != nil || graph == nil {
		return nil
	}
	seeds := make([][32]byte, len(input.Files))
	for _, owner := range meta {
		if ctx.Err() != nil {
			return nil
		}
		pkg := packages[owner.Path]
		for _, src := range pkg.Sources {
			i, found := graph.sources[ModuleSource{owner.ID, src.Path}]
			if !found {
				return nil
			}
			h := sha256.New()
			fmt.Fprintf(h, "%s %q %x\n", owner.Coordinate, src.Path, pkg.ManifestDigest)
			h.Write(src.Bytes)
			copy(seeds[i][:], h.Sum(nil))
		}
	}
	for _, seed := range seeds {
		if seed == [32]byte{} {
			return nil
		}
	}
	digests := graph.dependencyDigests(ctx, seeds)
	if digests == nil {
		return nil
	}
	result := templateSources{}
	for _, m := range live.Modules {
		if !eligible[m.Package] {
			continue
		}
		index, ok := graph.sources[ModuleSource{m.Package, m.SourcePath}]
		if !ok || graph.modules[index] != m.Path {
			return nil
		}
		if result[m.Package] == nil {
			result[m.Package] = map[string]packagecontent.Digest{}
		}
		for _, fn := range m.Functions {
			result[m.Package][fn.Name] = packagecontent.Digest(digests[index])
		}
	}
	return result
}
