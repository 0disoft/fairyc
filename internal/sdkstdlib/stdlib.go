// Package sdkstdlib owns the exact compiler-bundled Stage 0 Fairy standard-library package.
package sdkstdlib

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/source"
)

const (
	SDKIdentity      = "fairyc-sdk-stdlib/0"
	PackageUID       = "fairyc.std"
	PackageName      = "fairyc-std"
	Version          = "0.0.0-stage0.88"
	LanguageRevision = "fairyc-language/20"
	RuntimeABI       = "fairyc-runtime/0"
	PackagePath      = "@sdk/stdlib"
)

//go:embed sources/std/*.fy
var sourceFS embed.FS

type Source struct {
	Path   string
	Bytes  []byte
	Module *ast.Module
}

type Definition struct {
	Sources        []Source
	Modules        []packagegraph.Module
	Digest         packagecontent.Digest
	SourceIdentity string
}

// ReadSource serves source text directly from the embedded SDK catalog.
func ReadSource(relative string) ([]byte, error) {
	if !validSourcePath(relative) {
		return nil, fs.ErrNotExist
	}
	if relative == "std/vec.fy" {
		return slices.Clone(vectorSource), nil
	}
	return sourceFS.ReadFile("sources/" + relative)
}

func validSourcePath(relative string) bool {
	leaf, ok := strings.CutPrefix(relative, "std/")
	return ok && fs.ValidPath(relative) && !strings.Contains(leaf, "/") && strings.HasSuffix(leaf, ".fy")
}

func Load() (Definition, error) {
	return loadSources(sourceFS, "sources")
}

var bundledSourceIdentity = sync.OnceValues(func() (string, error) {
	files, err := readSourceFiles(sourceFS, "sources")
	if err != nil {
		return "", err
	}
	digest, err := packagecontent.Compute(files)
	if err != nil {
		return "", err
	}
	return SourceIdentity(SDKIdentity, RuntimeABI, digest), nil
})

// BundledSourceIdentity fingerprints the default SDK without building syntax.
// Consumers that admit SDK code still use Load or LoadVersion to parse it.
func BundledSourceIdentity() (string, error) { return bundledSourceIdentity() }

func readSourceFiles(files fs.FS, directory string) ([]packagecontent.File, error) {
	entries, err := fs.ReadDir(files, directory+"/std")
	if err != nil {
		return nil, err
	}
	digestFiles := make([]packagecontent.File, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".fy") {
			continue
		}
		relative := "std/" + entry.Name()
		contents, readErr := fs.ReadFile(files, directory+"/"+relative)
		if readErr != nil {
			return nil, readErr
		}
		digestFiles = append(digestFiles, packagecontent.File{Path: relative, Bytes: contents})
	}
	if len(digestFiles) == 0 {
		return nil, fmt.Errorf("embedded standard library has no Fairy source files")
	}
	return digestFiles, nil
}

func loadSources(files fs.FS, directory string) (Definition, error) {
	digestFiles, err := readSourceFiles(files, directory)
	if err != nil {
		return Definition{}, err
	}
	sources := make([]Source, 0, len(digestFiles))
	modules := make([]packagegraph.Module, 0, len(digestFiles))
	for _, file := range digestFiles {
		analysis, analyzeErr := frontend.AnalyzeSyntax(source.NewFile(file.Path, file.Bytes), source.DefaultLimits())
		if analyzeErr != nil || analysis.AST == nil || len(analysis.Tree.Diagnostics) != 0 {
			return Definition{}, fmt.Errorf("embedded standard library source %q is invalid", file.Path)
		}
		imports := make([]string, len(analysis.AST.Imports))
		for index, imported := range analysis.AST.Imports {
			imports[index] = imported.Path
		}
		sources = append(sources, Source{Path: file.Path, Bytes: file.Bytes, Module: analysis.AST})
		modules = append(modules, packagegraph.Module{Path: analysis.AST.Path, Imports: imports})
	}
	sort.Slice(modules, func(left, right int) bool { return modules[left].Path < modules[right].Path })
	digest, err := packagecontent.Compute(digestFiles)
	if err != nil {
		return Definition{}, err
	}
	return Definition{
		Sources: sources, Modules: modules,
		Digest: digest, SourceIdentity: SourceIdentity(SDKIdentity, RuntimeABI, digest),
	}, nil
}

func SourceIdentity(sdkIdentity, runtimeABI string, digest packagecontent.Digest) string {
	return strings.Join([]string{sdkIdentity, runtimeABI, digest.String()}, ";")
}
