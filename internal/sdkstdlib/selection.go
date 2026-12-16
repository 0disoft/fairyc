package sdkstdlib

import (
	"crypto/sha256"
	"fmt"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"slices"
)

// LoadImports follows actual SDK import edges. Source order must match the
// canonical bundle because storage authority checks both ASTs and bytes.
func LoadImports(version string, roots []string) (Definition, error) {
	bundle, err := findBundle(version)
	if err != nil {
		return Definition{}, err
	}
	var flags OptionalModules
	for _, name := range roots {
		flags |= OptionalModuleForImport(name)
	}
	for {
		files, err := bundle.sourceFiles(flags)
		if err != nil {
			return Definition{}, err
		}
		all, err := loadSources(files)
		if err != nil {
			return Definition{}, err
		}
		imports := map[string][]string{}
		for _, m := range all.Modules {
			imports[m.Path] = m.Imports
		}
		seen := map[string]bool{}
		queue := slices.Clone(roots)
		before := flags
		for len(queue) > 0 {
			name := queue[0]
			queue = queue[1:]
			if seen[name] {
				continue
			}
			seen[name] = true
			flags |= OptionalModuleForImport(name)
			queue = append(queue, imports[name]...)
		}
		if before != flags {
			continue
		}
		selected := []packagecontent.File{}
		for i, s := range all.Sources {
			if seen[s.Module.Path] {
				selected = append(selected, files[i])
			}
		}
		if len(selected) == 0 {
			return all, nil
		}
		return loadSources(selected)
	}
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
