package sdkstdlib

import (
	"crypto/sha256"
	"fmt"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"slices"
	"strings"
)

// LoadImports follows actual SDK import edges. Source order must match the
// canonical bundle because storage authority checks both ASTs and bytes.
func LoadImports(version string, roots []string) (Definition, error) {
	bundle, err := findBundle(version)
	if err != nil {
		return Definition{}, err
	}
	if version != NameFirstVersion {
		return Definition{}, fmt.Errorf("SDK import selection requires %s", NameFirstVersion)
	}
	// Enumerate only the fixed embedded catalog. Never turn user imports
	// into filesystem paths. Parse each reachable source exactly once.
	files, err := bundle.sourceFiles(AllOptionalModules | KernelModules)
	if err != nil {
		return Definition{}, err
	}
	byName := map[string]int{}
	for i, file := range files {
		byName[strings.ReplaceAll(strings.TrimSuffix(file.Path, ".fy"), "/", "::")] = i
	}
	seen := map[int]Source{}
	var modules []packagegraph.Module
	queue := slices.Clone(roots)
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		index, ok := byName[name]
		if !ok {
			continue
		}
		if _, ok := seen[index]; ok {
			continue
		}
		one, err := loadSources(files[index : index+1])
		if err != nil {
			return Definition{}, err
		}
		if one.Modules[0].Path != name {
			return Definition{}, fmt.Errorf("unexpected embedded module %q", name)
		}
		seen[index] = one.Sources[0]
		modules = append(modules, one.Modules[0])
		queue = append(queue, one.Modules[0].Imports...)
	}
	if len(seen) == 0 {
		return LoadWithModules(version, 0)
	}
	var selected []packagecontent.File
	var sources []Source
	for i, file := range files {
		if source, ok := seen[i]; ok {
			selected = append(selected, file)
			sources = append(sources, source)
		}
	}
	return assembleSources(selected, sources, modules)
}

func SourceHash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func (p Pin) matchesIndex() bool {
	if p.Version != NameFirstVersion || len(p.Files) > 128 {
		return false
	}
	var files []packagecontent.File
	for path, hash := range p.Files {
		b, err := ReadSource(p.Version, path)
		if err != nil || SourceHash(b) != hash {
			return false
		}
		files = append(files, packagecontent.File{Path: path, Bytes: b})
	}
	digest, err := packagecontent.Compute(files)
	return err == nil && digest == p.Digest
}
