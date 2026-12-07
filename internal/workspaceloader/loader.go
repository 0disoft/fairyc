// Package workspaceloader turns one local-exact Fairy C workspace into a validated package graph.
package workspaceloader

import (
	"context"
	"fmt"
	"io/fs"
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
	Path        string
	Directory   string
	SourceRoot  string
	Manifest    projectmanifest.Manifest
	Sources     []SourceFile
	Modules     []packagegraph.Module
	Digest      packagecontent.Digest
	SourceKind  string
	SDKIdentity string
	RuntimeABI  string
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
	rootManifest, err := readManifest(boundary, workspaceRoot, ".")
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
			manifest, err = readManifest(boundary, directory, packagePath)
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
		loaded, err := loadPackageOverlays(packagePath, directory, sourceRoot, manifest, &budget, overlays)
		if err != nil {
			return Workspace{}, err
		}
		pathIndexes[packagePath] = len(packages)
		packages = append(packages, loaded)
	}
	if err := validateDependencyDeclarations(packages, pathIndexes); err != nil {
		return Workspace{}, err
	}
	var pin *sdkstdlib.Pin
	sdkVersion := sdkstdlib.Version
	if readPin != nil {
		pin, err = readPin()
		if err != nil {
			return Workspace{}, err
		}
		if pin != nil {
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
	var relativePaths []string
	foldedPaths := make(map[string]string)
	err = walkSourceTree(sourceBoundary.FS(), budget, MaxSourceEntries, func(relativeName string, entry fs.DirEntry, walkErr error) error {
		path := filepath.Join(sourceRoot, filepath.FromSlash(relativeName))
		if budget.ctx != nil {
			if err := budget.ctx.Err(); err != nil {
				return err
			}
		}
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return &LoadError{Reason: ReasonSymlink, Path: portablePath(packagePath, sourceRoot, path), Detail: "source tree contains a symlink"}
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".fy" {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return &LoadError{Reason: ReasonSourceRoot, Path: portablePath(packagePath, sourceRoot, path), Detail: "source is not a regular file"}
		}
		relative, err := filepath.Rel(sourceRoot, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		folded := strings.ToLower(relative)
		if previous, collision := foldedPaths[folded]; collision {
			return &LoadError{Reason: ReasonSourceCaseCollision, Path: relative, Detail: fmt.Sprintf("collides with %q", previous)}
		}
		foldedPaths[folded] = relative
		relativePaths = append(relativePaths, relative)
		budget.files++
		if budget.files > MaxSourceFiles {
			return &LoadError{Reason: ReasonSourceLimit, Detail: fmt.Sprintf("workspace exceeds %d source files", MaxSourceFiles)}
		}
		return nil
	})
	if err != nil {
		return Package{}, normalizeLoadError(ReasonSourceRoot, packagePath, err)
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
		budget.bytes += int64(len(contents))
		if budget.bytes > MaxSourceBytes {
			return Package{}, &LoadError{Reason: ReasonSourceLimit, Detail: fmt.Sprintf("workspace exceeds %d source bytes", MaxSourceBytes)}
		}
		analysis, err := budget.syntax.analyze(absolute, relative, contents)
		if err != nil {
			return Package{}, &LoadError{Reason: ReasonSourceSyntax, Path: portablePath(packagePath, sourceRoot, absolute), Cause: err, Detail: err.Error()}
		}
		if analysis.AST == nil || len(analysis.Tree.Diagnostics) != 0 {
			return Package{}, &LoadError{
				Reason: ReasonSourceSyntax, Path: portablePath(packagePath, sourceRoot, absolute),
				Detail: fmt.Sprintf("parser diagnostics: %+v", analysis.Tree.Diagnostics),
				Source: slices.Clone(contents), Diagnostics: slices.Clone(analysis.Tree.Diagnostics),
				AbsoluteSourcePath: absolute, RelativeSourcePath: relative,
			}
		}
		if previous, duplicate := modulePaths[analysis.AST.Path]; duplicate {
			return Package{}, &LoadError{Reason: ReasonDuplicateModule, Path: analysis.AST.Path, Detail: fmt.Sprintf("declared by %q and %q", previous, relative)}
		}
		modulePaths[analysis.AST.Path] = relative
		imports := make([]string, len(analysis.AST.Imports))
		for index, imported := range analysis.AST.Imports {
			imports[index] = imported.Path
		}
		modules = append(modules, packagegraph.Module{Path: analysis.AST.Path, Imports: imports})
		sources = append(sources, SourceFile{Path: relative, Bytes: slices.Clone(contents), Module: analysis.AST})
		digestFiles = append(digestFiles, packagecontent.File{Path: relative, Bytes: contents})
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
	needsVector := false
	for _, node := range graph.Nodes {
		needsStandardLibrary := false
		for _, module := range node.Modules {
			for _, imported := range module.Imports {
				needsVector = needsVector || imported == "std::vec"
				if imported == "std" || strings.HasPrefix(imported, "std::") {
					needsStandardLibrary = true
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
		definition, err = sdkstdlib.LoadVersion(version, needsVector)
	}
	if err != nil {
		return nil, packagegraph.Graph{}, nil, &LoadError{Reason: ReasonStandardLibrary, Cause: err, Detail: err.Error()}
	}
	if pin != nil && definition.Digest != pin.Digest {
		// An editor can add or remove std::vec before refreshing the lock.
		// Authenticate the locked bundle while using the current import shape.
		matches := false
		if editor {
			alternate, loadErr := sdkstdlib.LoadVersion(version, !needsVector)
			matches = loadErr == nil && alternate.Digest == pin.Digest
		}
		if !matches {
			return nil, packagegraph.Graph{}, nil, &LoadError{
				Reason: ReasonStandardLibrary,
				Detail: fmt.Sprintf("lockfile is stale for the current workspace: SDK %q source digest does not match the bundled source for its imports", version),
			}
		}
	}
	manifest := projectmanifest.Manifest{Schema: projectmanifest.SchemaVersion, Package: projectmanifest.Package{UID: sdkstdlib.PackageUID, Name: sdkstdlib.PackageName, Version: version, Language: sdkstdlib.LanguageRevision, Source: "src"}}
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
	rootLanguage := packages[0].Manifest.Package.Language
	if rootLanguage != sdkstdlib.LanguageRevision {
		return &LoadError{
			Reason: ReasonLanguageMismatch,
			Path:   packages[0].Path,
			Detail: fmt.Sprintf("got %q, compiler requires %q", rootLanguage, sdkstdlib.LanguageRevision),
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
