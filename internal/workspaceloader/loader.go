// Package workspaceloader turns one local-exact Fairy C workspace into a validated package graph.
package workspaceloader

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/syntax"
)

const (
	MaxPackages    = 1024
	MaxSourceFiles = 4096
	MaxSourceBytes = 64 << 20

	ReasonRoot                = "invalid-workspace-root"
	ReasonPath                = "invalid-workspace-path"
	ReasonPathCase            = "noncanonical-path-case"
	ReasonSymlink             = "symlink-not-supported"
	ReasonManifest            = "invalid-project-manifest"
	ReasonNestedWorkspace     = "nested-workspace"
	ReasonOverlappingMember   = "overlapping-workspace-member"
	ReasonDuplicatePackageUID = "duplicate-package-uid"
	ReasonUnknownDependency   = "unknown-path-dependency"
	ReasonDependencyVersion   = "dependency-version-mismatch"
	ReasonLanguageMismatch    = "language-revision-mismatch"
	ReasonSourceRoot          = "invalid-source-root"
	ReasonSourceCaseCollision = "source-path-case-collision"
	ReasonSourceLimit         = "source-limit-exceeded"
	ReasonSourceSyntax        = "invalid-source-syntax"
	ReasonDuplicateModule     = "duplicate-module-path"
	ReasonPackageGraph        = "invalid-package-graph"
	ReasonStandardLibrary     = "invalid-standard-library"
)

const (
	SourceKindLocal = "local"
	SourceKindSDK   = "sdk"
)

// LoadError provides stable internal failure categories without freezing public diagnostics.
type LoadError struct {
	Cause              error
	Reason             string
	Path               string
	Detail             string
	Source             []byte
	Diagnostics        []diagnostic.Diagnostic
	AbsoluteSourcePath string
	RelativeSourcePath string
}

func (e *LoadError) Unwrap() error { return e.Cause }

func (e *LoadError) Error() string {
	if e.Path == "" {
		return fmt.Sprintf("workspace %s: %s", e.Reason, e.Detail)
	}
	return fmt.Sprintf("workspace %s %s: %s", e.Path, e.Reason, e.Detail)
}

// SourceFile preserves the exact source bytes and parsed module needed by later compiler stages.
type SourceFile struct {
	Path   string
	Bytes  []byte
	Module *ast.Module
	Test   bool
}

// Package is one source catalog package, either an explicitly declared local member or an exact
// compiler-bundled SDK package.
type Package struct {
	Path           string
	Directory      string
	SourceRoot     string
	Manifest       projectmanifest.Manifest
	ManifestDigest [sha256.Size]byte `json:"-"`
	Sources        []SourceFile
	Modules        []packagegraph.Module
	Digest         packagecontent.Digest
	SourceKind     string
	SDKIdentity    string
	RuntimeABI     string
}

// Workspace is the validated catalog and root-reachable, feature-distinct resolved graph.
type Workspace struct {
	Root            string
	Packages        []Package
	Instances       []Instance
	Graph           packagegraph.Graph
	Resolution      packagegraph.Result
	sdkVersion      string
	vectorCandidate bool
}

// Instance maps one internal graph node to its canonical local package path and feature set.
type Instance struct {
	NodeID      string
	PackagePath string
	Features    []string
}

// Package returns one catalog package by its canonical workspace-relative path.
func (workspace Workspace) Package(path string) (Package, bool) {
	for _, loaded := range workspace.Packages {
		if loaded.Path == path {
			return loaded, true
		}
	}
	return Package{}, false
}

type limits struct {
	ctx     context.Context
	files   int
	bytes   int64
	entries int
	root    *os.Root
	syntax  *editorSyntaxReuse
}

// Load reads only the named root manifest, its explicit members, and their explicit source roots.
// It performs no parent search, recursive manifest discovery, network access, or lockfile writes.
func Load(root string) (Workspace, error) { return LoadContext(context.Background(), root) }
func LoadContext(ctx context.Context, root string) (Workspace, error) {
	return loadWorkspaceOverlaysContext(ctx, root, false, nil)
}

// LoadWithSDKPin reads the pin once after validating local sources and before
// injecting the SDK. The caller still verifies the complete workspace lock.
func LoadWithSDKPin(root string, readPin func() (*sdkstdlib.Pin, error)) (Workspace, error) {
	return loadWorkspaceInputs(context.Background(), root, false, nil, nil, readPin)
}

// SDKVersion reports the source revision used for SDK injection and test overlays.
func (workspace Workspace) SDKVersion() string {
	if workspace.sdkVersion != "" {
		return workspace.sdkVersion
	}
	return sdkstdlib.Version
}

// WithSDKVersion reuses the loaded production sources and resolves them with a
// different bundled SDK. The caller owns verification and lockfile publication.
func WithSDKVersion(workspace Workspace, version string) (Workspace, error) {
	if _, found := workspace.Package(sdkstdlib.PackagePath); !found || workspace.vectorCandidate {
		return Workspace{}, &LoadError{Reason: ReasonStandardLibrary, Detail: "SDK reselection requires a workspace using the bundled standard library"}
	}
	packages := make([]Package, 0, len(workspace.Packages)-1)
	indexes := make(map[string]int, len(workspace.Packages)-1)
	for _, loaded := range workspace.Packages {
		if loaded.SourceKind == SourceKindSDK {
			continue
		}
		indexes[loaded.Path] = len(packages)
		packages = append(packages, loaded)
	}
	workspace.Packages, workspace.sdkVersion = packages, version
	return resolveWorkspacePackages(workspace, indexes, version, nil, false)
}

func loadWorkspace(root string, vectorCandidate bool) (Workspace, error) {
	return loadWorkspaceOverlays(root, vectorCandidate, nil)
}

func loadWorkspaceOverlays(root string, vectorCandidate bool, overlays map[string][]byte) (Workspace, error) {
	return loadWorkspaceOverlaysContext(context.Background(), root, vectorCandidate, overlays)
}

func loadWorkspaceOverlaysContext(ctx context.Context, root string, vectorCandidate bool, overlays map[string][]byte) (result Workspace, err error) {
	return loadWorkspaceInputs(ctx, root, vectorCandidate, overlays, nil, nil)
}

func loadWorkspaceInputs(ctx context.Context, root string, vectorCandidate bool, overlays map[string][]byte, reuse *editorSyntaxReuse, readPin func() (*sdkstdlib.Pin, error)) (result Workspace, err error) {
	return loadVersionedInputs(ctx, root, vectorCandidate, overlays, reuse, readPin, currentInputs)
}

// LoadMigration projects only language 20 manifests into the current graph.
// Ordinary loading still rejects every earlier language.
func LoadMigration(root string) (Workspace, error) {
	return loadVersionedInputs(context.Background(), root, false, nil, nil, nil, migrationInputs)
}

type inputMode uint8

const (
	currentInputs inputMode = iota
	migrationInputs
	archivedInputs
)

// LoadArchivedReview is restricted to checking source identities in language 20 review bundles.
func LoadArchivedReview(ctx context.Context, root string, readPin func() (*sdkstdlib.Pin, error)) (Workspace, error) {
	return loadVersionedInputs(ctx, root, false, nil, nil, readPin, archivedInputs)
}

func loadVersionedInputs(ctx context.Context, root string, vectorCandidate bool, overlays map[string][]byte, reuse *editorSyntaxReuse, readPin func() (*sdkstdlib.Pin, error), mode inputMode) (result Workspace, err error) {
	if err := ctx.Err(); err != nil {
		return Workspace{}, err
	}
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			result, err = Workspace{}, canceled
		}
	}()
	workspaceRoot, err := resolveRoot(root)
	if err != nil {
		return Workspace{}, err
	}
	boundary, err := openWorkspaceRoot(workspaceRoot)
	if err != nil {
		return Workspace{}, normalizeLoadError(ReasonRoot, workspaceRoot, err)
	}
	defer boundary.Close()
	var manifestDigest [sha256.Size]byte
	rootManifest, err := readManifestDigest(boundary, workspaceRoot, ".", &manifestDigest)
	if err != nil {
		return Workspace{}, err
	}
	if len(rootManifest.Workspace.Members)+1 > MaxPackages {
		return Workspace{}, &LoadError{Reason: ReasonPath, Detail: fmt.Sprintf("workspace exceeds %d packages", MaxPackages)}
	}
	if err := rejectOverlappingMembers(rootManifest.Workspace.Members); err != nil {
		return Workspace{}, err
	}

	packagePaths := make([]string, 0, len(rootManifest.Workspace.Members)+1)
	packagePaths = append(packagePaths, ".")
	packagePaths = append(packagePaths, rootManifest.Workspace.Members...)
	packages := make([]Package, 0, len(packagePaths))
	uidPaths := make(map[string]string, len(packagePaths))
	pathIndexes := make(map[string]int, len(packagePaths))
	if reuse != nil {
		reuse.next.root = workspaceRoot
	}
	budget := limits{ctx: ctx, root: boundary, syntax: reuse}
	directories := newDirectoryResolver()
	directories.budget = &budget
	directories.root = boundary
	for _, packagePath := range packagePaths {
		if err := ctx.Err(); err != nil {
			return Workspace{}, err
		}
		directory := workspaceRoot
		manifest := rootManifest
		if packagePath != "." {
			directory, err = directories.resolve(workspaceRoot, packagePath)
			if err != nil {
				return Workspace{}, err
			}
			manifest, err = readManifestDigest(boundary, directory, packagePath, &manifestDigest)
			if err != nil {
				return Workspace{}, err
			}
			if manifest.Workspace.Present {
				return Workspace{}, &LoadError{Reason: ReasonNestedWorkspace, Path: packagePath, Detail: "member manifests cannot declare [workspace]"}
			}
		}
		if previous, duplicate := uidPaths[manifest.Package.UID]; duplicate {
			return Workspace{}, &LoadError{Reason: ReasonDuplicatePackageUID, Path: packagePath, Detail: fmt.Sprintf("package UID %q is also declared by %q", manifest.Package.UID, previous)}
		}
		uidPaths[manifest.Package.UID] = packagePath
		sourceRoot, err := directories.resolve(directory, manifest.Package.Source)
		if err != nil {
			return Workspace{}, &LoadError{Reason: ReasonSourceRoot, Path: packagePath + "/" + manifest.Package.Source, Cause: err, Detail: err.Error()}
		}
		if mode == migrationInputs && manifest.Package.Language == "fairyc-language/20" {
			manifest.Package.Language = sdkstdlib.LanguageRevision
		}
		loaded, err := loadPackageOverlays(packagePath, directory, sourceRoot, manifest, &budget, overlays)
		if err != nil {
			return Workspace{}, err
		}
		loaded.ManifestDigest = manifestDigest
		pathIndexes[packagePath] = len(packages)
		packages = append(packages, loaded)
	}
	language := sdkstdlib.LanguageRevision
	if mode == archivedInputs {
		language = "fairyc-language/20"
	}
	if err := validateDeclarationsForLanguage(packages, pathIndexes, language); err != nil {
		return Workspace{}, err
	}
	var pin *sdkstdlib.Pin
	sdkVersion := sdkstdlib.Version
	if !vectorCandidate && source.NameFirst(packages[pathIndexes["."]].Manifest.Package.Language) {
		sdkVersion = sdkstdlib.NameFirstVersion
	}
	if readPin != nil {
		pin, err = readPin()
		if err != nil {
			return Workspace{}, err
		}
		if pin != nil {
			if source.StrictOwnership(packages[0].Manifest.Package.Language) && pin.Version != sdkstdlib.NameFirstVersion {
				return Workspace{}, &LoadError{Reason: ReasonLanguageMismatch, Path: ".", Detail: fmt.Sprintf("%s requires SDK %s", strings.Replace(packages[0].Manifest.Package.Language, "fairyc-language/", "language ", 1), sdkstdlib.NameFirstVersion)}
			}
			sdkVersion = pin.Version
		}
	}
	return resolveWorkspacePackages(Workspace{
		Root: workspaceRoot, Packages: packages, sdkVersion: sdkVersion, vectorCandidate: vectorCandidate,
	}, pathIndexes, sdkVersion, pin, reuse != nil)
}

func resolveWorkspacePackages(workspace Workspace, pathIndexes map[string]int, sdkVersion string, pin *sdkstdlib.Pin, editor bool) (Workspace, error) {
	graph, instances := buildGraph(workspace.Packages, pathIndexes)
	packages, graph, instances, err := injectStandardLibrary(workspace.Packages, graph, instances, sdkVersion, workspace.vectorCandidate, pin, editor)
	if err != nil {
		return Workspace{}, err
	}
	resolution, rejection, err := packagegraph.Resolve(graph)
	if err != nil {
		return Workspace{}, &LoadError{Reason: ReasonPackageGraph, Cause: err, Detail: err.Error()}
	}
	if rejection != nil {
		return Workspace{}, &LoadError{Reason: ReasonPackageGraph, Detail: fmt.Sprintf("%s: %v", rejection.Reason, rejection.Subjects)}
	}
	workspace.Packages, workspace.Instances, workspace.Graph, workspace.Resolution = packages, instances, graph, resolution
	return workspace, nil
}

func resolveRoot(root string) (string, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", &LoadError{Reason: ReasonRoot, Cause: err, Detail: err.Error()}
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return "", &LoadError{Reason: ReasonRoot, Path: absolute, Cause: err, Detail: err.Error()}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", &LoadError{Reason: ReasonSymlink, Path: absolute, Detail: "workspace root cannot be a symlink"}
	}
	if !info.IsDir() {
		return "", &LoadError{Reason: ReasonRoot, Path: absolute, Detail: "workspace root is not a directory"}
	}
	return filepath.Clean(absolute), nil
}

func readManifest(root *os.Root, directory, packagePath string) (projectmanifest.Manifest, error) {
	return readManifestDigest(root, directory, packagePath, nil)
}

func readManifestDigest(root *os.Root, directory, packagePath string, digest *[sha256.Size]byte) (projectmanifest.Manifest, error) {
	path := filepath.Join(directory, projectmanifest.FileName)
	name, err := relativeToRoot(root, path)
	if err != nil {
		return projectmanifest.Manifest{}, err
	}
	contents, err := readBoundedRootFile(root, name, projectmanifest.MaxBytes)
	if err != nil {
		return projectmanifest.Manifest{}, &LoadError{Reason: ReasonManifest, Path: packagePath + "/" + projectmanifest.FileName, Cause: err, Detail: err.Error()}
	}
	manifest, err := projectmanifest.Parse(contents)
	if err != nil {
		return projectmanifest.Manifest{}, &LoadError{Reason: ReasonManifest, Path: packagePath + "/" + projectmanifest.FileName, Cause: err, Detail: err.Error()}
	}
	if digest != nil {
		*digest = sha256.Sum256(contents)
	}
	return manifest, nil
}

type memberPathNode struct {
	children map[string]*memberPathNode
	member   int // -1 unless a previously accepted path ends here.
	first    int // Earliest source-order member at or below this node.
}

func rejectOverlappingMembers(members []string) error {
	root := memberPathNode{member: -1}
	for index, member := range members {
		node := &root
		for _, component := range strings.Split(strings.ToLower(member), "/") {
			if node.member >= 0 {
				return &LoadError{Reason: ReasonOverlappingMember, Path: member, Detail: fmt.Sprintf("overlaps member %q", members[node.member])}
			}
			if node.children == nil {
				node.children = make(map[string]*memberPathNode)
			}
			child := node.children[component]
			if child == nil {
				child = &memberPathNode{member: -1, first: index}
				node.children[component] = child
			}
			node = child
		}
		if node.first < index {
			// Accepted paths cannot overlap each other. The earliest descendant
			// therefore reproduces the original pairwise diagnostic order.
			if node.member >= 0 {
				return &LoadError{Reason: ReasonPathCase, Path: member, Detail: fmt.Sprintf("collides with member %q", members[node.member])}
			}
			return &LoadError{Reason: ReasonOverlappingMember, Path: member, Detail: fmt.Sprintf("overlaps member %q", members[node.first])}
		}
		node.member = index
	}
	return nil
}

func loadPackage(packagePath, directory, sourceRoot string, manifest projectmanifest.Manifest, budget *limits) (Package, error) {
	return loadPackageOverlays(packagePath, directory, sourceRoot, manifest, budget, nil)
}

func loadPackageOverlays(packagePath, directory, sourceRoot string, manifest projectmanifest.Manifest, budget *limits, overlays map[string][]byte) (Package, error) {
	if budget.ctx != nil {
		if err := budget.ctx.Err(); err != nil {
			return Package{}, err
		}
	}
	sourceBoundary, err := openSourceBoundary(budget, sourceRoot)
	if err != nil {
		return Package{}, normalizeLoadError(ReasonSourceRoot, packagePath, err)
	}
	defer sourceBoundary.Close()
	relativePaths, foldedPaths, err := packageSourcePaths(sourceBoundary, packagePath, sourceRoot, budget)
	if err != nil {
		return Package{}, err
	}
	for absolute := range overlays {
		relative, err := filepath.Rel(sourceRoot, absolute)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			continue
		}
		relative = filepath.ToSlash(relative)
		folded := strings.ToLower(relative)
		if previous, exists := foldedPaths[folded]; exists {
			if previous != relative {
				return Package{}, &LoadError{Reason: ReasonSourceCaseCollision, Path: relative, Detail: "overlay case collision"}
			}
			continue
		}
		foldedPaths[folded] = relative
		relativePaths = append(relativePaths, relative)
		budget.files++
		if budget.files > MaxSourceFiles {
			return Package{}, &LoadError{Reason: ReasonSourceLimit, Detail: "overlay source limit"}
		}
	}
	if len(relativePaths) == 0 {
		return Package{}, &LoadError{Reason: ReasonSourceRoot, Path: packagePath, Detail: "source root contains no .fy files"}
	}
	slices.Sort(relativePaths)
	sources := make([]SourceFile, 0, len(relativePaths))
	digestFiles := make([]packagecontent.File, 0, len(relativePaths))
	modules := make([]packagegraph.Module, 0, len(relativePaths))
	modulePaths := make(map[string]string, len(relativePaths))
	trees := map[string]*syntax.Tree{}
	for _, relative := range relativePaths {
		if budget.ctx != nil {
			if err := budget.ctx.Err(); err != nil {
				return Package{}, err
			}
		}
		absolute := filepath.Join(sourceRoot, filepath.FromSlash(relative))
		contents, overlaid := overlays[absolute]
		var err error
		if !overlaid {
			contents, err = readBoundedRootFile(sourceBoundary, filepath.FromSlash(relative), source.DefaultLimits().MaxBytes)
		}
		if len(contents) > source.DefaultLimits().MaxBytes {
			err = fmt.Errorf("overlay exceeds source byte limit")
		}
		if err != nil {
			return Package{}, &LoadError{Reason: ReasonSourceRoot, Path: portablePath(packagePath, sourceRoot, absolute), Cause: err, Detail: err.Error()}
		}
		file, module, loadErr := budget.parsePackageSource(SourceFile{Path: relative, Bytes: contents}, absolute, modulePaths, trees)
		if loadErr != nil {
			if loadErr.Reason == ReasonSourceSyntax {
				loadErr.Path = portablePath(packagePath, sourceRoot, absolute)
			}
			return Package{}, loadErr
		}
		if file.Module != nil && file.Module.V2 != source.NameFirst(manifest.Package.Language) {
			return Package{}, &LoadError{Reason: ReasonLanguageMismatch, Path: portablePath(packagePath, sourceRoot, absolute), Detail: "name-first sources require fairyc-language/22 and cannot mix with module declarations"}
		}
		sources = append(sources, file)
		modules = append(modules, module)
		digestFiles = append(digestFiles, packagecontent.File{Path: relative, Bytes: contents})
	}
	linked, err := syntax.LinkValues(trees)
	if err != nil {
		return Package{}, &LoadError{Reason: ReasonSourceSyntax, Path: packagePath, Detail: err.Error()}
	}
	for i, file := range sources {
		if tree := linked[file.Path]; tree != nil {
			m, err := ast.Lower(tree)
			if err != nil {
				return Package{}, &LoadError{Reason: ReasonSourceSyntax, Path: file.Path, Detail: err.Error()}
			}
			sources[i].Module = m
		}
	}
	slices.SortFunc(modules, func(left, right packagegraph.Module) int { return strings.Compare(left.Path, right.Path) })
	digest, err := packagecontent.Compute(digestFiles)
	if err != nil {
		return Package{}, &LoadError{Reason: ReasonSourceRoot, Path: packagePath, Cause: err, Detail: err.Error()}
	}
	return Package{Path: packagePath, Directory: directory, SourceRoot: sourceRoot, Manifest: manifest, Sources: sources, Modules: modules, Digest: digest, SourceKind: SourceKindLocal}, nil
}

func injectStandardLibrary(packages []Package, graph packagegraph.Graph, instances []Instance, version string, vectorCandidate bool, pin *sdkstdlib.Pin, editor bool) ([]Package, packagegraph.Graph, []Instance, error) {
	owners := make([]string, 0)
	var optionalModules sdkstdlib.OptionalModules
	var roots []string
	for _, node := range graph.Nodes {
		needsStandardLibrary := false
		for _, module := range node.Modules {
			for _, imported := range module.Imports {
				optionalModules |= sdkstdlib.OptionalModuleForImport(imported)
				if imported == "std" || strings.HasPrefix(imported, "std::") {
					needsStandardLibrary = true
					roots = append(roots, imported)
				}
			}
		}
		if needsStandardLibrary {
			owners = append(owners, node.ID)
		}
	}
	if len(owners) == 0 {
		return packages, graph, instances, nil
	}
	var definition sdkstdlib.Definition
	var err error
	sdkIdentity := sdkstdlib.SDKIdentity
	if vectorCandidate {
		definition, err = sdkstdlib.LoadVectorCandidate()
		sdkIdentity = sdkstdlib.VectorCandidateIdentity
	} else {
		if version == sdkstdlib.NameFirstVersion && sdkstdlib.IndexedImports(roots) {
			definition, err = sdkstdlib.LoadImports(version, roots)
			if err == nil && pin != nil && pin.Digest != definition.Digest && len(pin.Files) == 0 {
				if old, e := sdkstdlib.LoadWithModules(version, optionalModules); e == nil && old.Digest == pin.Digest {
					definition = old
				}
			}
		} else {
			definition, err = sdkstdlib.LoadWithModules(version, optionalModules)
		}
	}
	if err != nil {
		return nil, packagegraph.Graph{}, nil, &LoadError{Reason: ReasonStandardLibrary, Cause: err, Detail: err.Error()}
	}
	if pin != nil && definition.Digest != pin.Digest {
		// An editor can add or remove optional imports before refreshing the lock.
		// Authenticate the locked bundle while using the current import shape.
		if !editor || !sdkstdlib.MatchesBundledDigest(*pin) {
			return nil, packagegraph.Graph{}, nil, &LoadError{
				Reason: ReasonStandardLibrary,
				Detail: fmt.Sprintf("lockfile is stale for the current workspace: SDK %q source digest does not match the bundled source for its imports", version),
			}
		}
	}
	manifest := projectmanifest.Manifest{Schema: projectmanifest.SchemaVersion, Package: projectmanifest.Package{UID: sdkstdlib.PackageUID, Name: sdkstdlib.PackageName, Version: version, Language: sdkstdlib.LanguageRevision, Source: "src"}}
	if version == sdkstdlib.NameFirstVersion {
		manifest.Package.Language = source.LanguageV2
	}
	sources := make([]SourceFile, len(definition.Sources))
	for index, file := range definition.Sources {
		sources[index] = SourceFile{Path: file.Path, Bytes: slices.Clone(file.Bytes), Module: file.Module}
	}
	packages = append(packages, Package{
		Path: sdkstdlib.PackagePath, Manifest: manifest, Sources: sources,
		Modules: slices.Clone(definition.Modules), Digest: definition.Digest,
		SourceKind: SourceKindSDK, SDKIdentity: sdkIdentity, RuntimeABI: sdkstdlib.RuntimeABI,
	})
	const standardLibraryNode = "sdk:stdlib[]"
	graph.Nodes = append(graph.Nodes, packagegraph.Node{
		ID: standardLibraryNode, Role: packagegraph.RoleStandardLibrary,
		Identity: packagegraph.Identity{PackageUID: sdkstdlib.PackageUID, SourceIdentity: definition.SourceIdentity, VersionIdentity: version, Features: []string{}},
		Modules:  slices.Clone(definition.Modules),
	})
	instances = append(instances, Instance{NodeID: standardLibraryNode, PackagePath: sdkstdlib.PackagePath, Features: []string{}})
	for _, owner := range owners {
		graph.Dependencies = append(graph.Dependencies, packagegraph.Dependency{Owner: owner, Binding: "stdlib", Target: standardLibraryNode})
	}
	return packages, graph, instances, nil
}

func validateDependencyDeclarations(packages []Package, pathIndexes map[string]int) error {
	return validateDeclarationsForLanguage(packages, pathIndexes, sdkstdlib.LanguageRevision)
}

func validateDeclarationsForLanguage(packages []Package, pathIndexes map[string]int, language string) error {
	rootLanguage := packages[0].Manifest.Package.Language
	if rootLanguage != language && !(language == sdkstdlib.LanguageRevision && source.NameFirst(rootLanguage)) {
		detail := fmt.Sprintf("got %q, compiler requires %q", rootLanguage, language)
		if rootLanguage == "fairyc-language/20" {
			detail += ", run fairyc migrate --plan"
		}
		return &LoadError{
			Reason: ReasonLanguageMismatch,
			Path:   packages[0].Path,
			Detail: detail,
		}
	}
	for _, loaded := range packages {
		if loaded.Manifest.Package.UID == sdkstdlib.PackageUID {
			return &LoadError{Reason: ReasonStandardLibrary, Path: loaded.Path, Detail: fmt.Sprintf("package UID %q is reserved by the SDK", sdkstdlib.PackageUID)}
		}
		for _, module := range loaded.Modules {
			if module.Path == "std" || strings.HasPrefix(module.Path, "std::") {
				return &LoadError{Reason: ReasonStandardLibrary, Path: loaded.Path + ":" + module.Path, Detail: "module namespace is reserved by the SDK"}
			}
		}
		if loaded.Manifest.Package.Language != rootLanguage {
			return &LoadError{Reason: ReasonLanguageMismatch, Path: loaded.Path, Detail: fmt.Sprintf("got %q, root requires %q", loaded.Manifest.Package.Language, rootLanguage)}
		}
		for _, dependency := range loaded.Manifest.Dependencies {
			if dependency.Binding == "stdlib" {
				return &LoadError{Reason: ReasonStandardLibrary, Path: loaded.Path + ":" + dependency.Binding, Detail: "dependency binding is reserved for SDK injection"}
			}
			targetIndex, found := pathIndexes[dependency.Path]
			if !found || dependency.Path == "." {
				return &LoadError{Reason: ReasonUnknownDependency, Path: loaded.Path + ":" + dependency.Binding, Detail: fmt.Sprintf("path %q is not an explicit workspace member", dependency.Path)}
			}
			target := packages[targetIndex]
			if dependency.Version != target.Manifest.Package.Version {
				return &LoadError{Reason: ReasonDependencyVersion, Path: loaded.Path + ":" + dependency.Binding, Detail: fmt.Sprintf("requires %q, member %q declares %q", dependency.Version, dependency.Path, target.Manifest.Package.Version)}
			}
		}
	}
	return nil
}

func buildGraph(packages []Package, pathIndexes map[string]int) (packagegraph.Graph, []Instance) {
	type instance struct {
		path     string
		features []string
	}
	root := instance{path: "."}
	queue := []instance{root}
	seen := map[string]string{instanceKey(root): nodeID(root)}
	graph := packagegraph.Graph{}
	instances := make([]Instance, 0)
	for next := 0; next < len(queue); next++ {
		current := queue[next]
		loaded := packages[pathIndexes[current.path]]
		role := packagegraph.RoleDependency
		if current.path == "." {
			role = packagegraph.RoleRoot
		}
		graph.Nodes = append(graph.Nodes, packagegraph.Node{
			ID: nodeID(current), Role: role,
			Identity: packagegraph.Identity{
				PackageUID: loaded.Manifest.Package.UID, SourceIdentity: loaded.Digest.String(),
				VersionIdentity: loaded.Manifest.Package.Version, Features: slices.Clone(current.features),
			},
			Modules: slices.Clone(loaded.Modules),
		})
		instances = append(instances, Instance{NodeID: nodeID(current), PackagePath: current.path, Features: slices.Clone(current.features)})
		for _, dependency := range loaded.Manifest.Dependencies {
			target := instance{path: dependency.Path, features: slices.Clone(dependency.Features)}
			key := instanceKey(target)
			targetID, found := seen[key]
			if !found {
				targetID = nodeID(target)
				seen[key] = targetID
				queue = append(queue, target)
			}
			graph.Dependencies = append(graph.Dependencies, packagegraph.Dependency{Owner: nodeID(current), Binding: dependency.Binding, Target: targetID})
		}
	}
	return graph, instances
}

func instanceKey(value struct {
	path     string
	features []string
}) string {
	return value.path + "\x00" + strings.Join(value.features, "\x00")
}

func nodeID(value struct {
	path     string
	features []string
}) string {
	path := value.path
	if path == "." {
		path = "root"
	}
	return "pkg:" + path + "[" + strings.Join(value.features, ",") + "]"
}

func portablePath(packagePath, sourceRoot, absolute string) string {
	relative, err := filepath.Rel(sourceRoot, absolute)
	if err != nil {
		return packagePath
	}
	if packagePath == "." {
		return filepath.ToSlash(relative)
	}
	return packagePath + "/" + filepath.ToSlash(relative)
}

func normalizeLoadError(reason, path string, err error) error {
	if _, ok := err.(*LoadError); ok {
		return err
	}
	return &LoadError{Reason: reason, Path: path, Cause: err, Detail: err.Error()}
}
