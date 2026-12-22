package sdkstdlib

import (
	"crypto/sha256"
	"fmt"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"maps"
	"slices"
	"strings"
	"sync"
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
	catalog, err := extensions()
	if err != nil {
		return Definition{}, err
	}
	for _, name := range slices.Sorted(maps.Keys(catalog)) {
		if OptionalModuleForImport(name) != 0 {
			continue
		}
		path := catalog[name]
		data, e := bundle.readSource(path)
		if e != nil {
			return Definition{}, e
		}
		files = append(files, packagecontent.File{Path: path, Bytes: data})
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

// Catalogued extensions are discovered from embedded files. Bit positions
// belong only to historical SDK layouts, never to new modules.
var extensions = sync.OnceValues(func() (map[string]string, error) {
	entries, err := bundles.ReadDir("namefirst/optional/std")
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".fy") {
			continue
		}
		name := "std::" + strings.TrimSuffix(e.Name(), ".fy")
		if OptionalModuleForImport(name)&AllOptionalModules == 0 {
			result[name] = "std/" + e.Name()
		}
	}
	return result, nil
})

func IndexedModule(name string) bool     { m, _ := extensions(); return m[name] != "" }
func IndexedImports(names []string) bool { return slices.ContainsFunc(names, IndexedModule) }
func RuntimeRequirement(name string) string {
	switch name {
	case "std::matcher":
		return "malloc, free"
	case "std::memory":
		return "aligned_alloc, free"
	case "std::simd":
		return "Linux hardware helpers"
	case "std::vec", "std::allocator":
		return "private storage"
	case "std::search", "std::numeric", "std::engine":
		return "scalar or vector IR"
	default:
		return "SDK core"
	}
}
