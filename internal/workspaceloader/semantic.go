package workspaceloader

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/source"
)

const (
	SemanticFileSource = "source"
	SemanticFileTest   = "test"
)

// SemanticFile is one exact package-relative source identity available to downstream immutable
// compiler-fact consumers without exposing source text or an absolute path.
type SemanticFile struct {
	Package hir.PackageID
	Path    string
	Digest  packagecontent.FileDigest
	LineMap packagecontent.LineMapID
	Kind    string
}

// SemanticPackage binds one disposable semantic package number to the exact resolved inputs used
// by package interface hashing, compilation caches, and immutable Atlas snapshots.
type SemanticPackage struct {
	ID           hir.PackageID
	PackageUID   string
	Name         string
	Version      string
	Language     string
	Instance     packagegraph.InstanceID
	Coordinate   packagegraph.CoordinateID
	Path         string
	Source       packagecontent.Digest
	SourceKind   string
	RuntimeABI   string
	Features     []string
	Role         string
	Dependencies []hir.PackageID
}

func semanticPackageID(classIndex int) hir.PackageID {
	return hir.PackageID(classIndex + 1)
}

func semanticClassIndex(packageID hir.PackageID) int {
	return int(packageID) - 1
}

// representativeNode selects the canonical member of a checked nonempty class.
func representativeNode(class packagegraph.InstanceClass) string {
	return class.Members[0]
}

// semanticCatalog indexes the current workspace slices and keeps first matches.
func (workspace Workspace) semanticCatalog() (map[string]*Instance, map[string]*Package) {
	instances := make(map[string]*Instance, len(workspace.Instances))
	for index := range workspace.Instances {
		instance := &workspace.Instances[index]
		if instances[instance.NodeID] == nil {
			instances[instance.NodeID] = instance
		}
	}
	packages := make(map[string]*Package, len(workspace.Packages))
	for index := range workspace.Packages {
		loaded := &workspace.Packages[index]
		if packages[loaded.Path] == nil {
			packages[loaded.Path] = loaded
		}
	}
	return instances, packages
}

// SemanticInput converts the validated, root-reachable instance graph into build-local package
// numbers and exact import-provider bindings. Numeric ids never enter lockfiles or diagnostics.
func (workspace Workspace) SemanticInput() (semantic.PackageInput, error) {
	return workspace.semanticInput(nil)
}

// SemanticSourcePackage links one build-local owner to its loaded source
// catalog. Callers borrow the package and its sources for the same analysis.
type SemanticSourcePackage struct {
	ID      hir.PackageID
	Package *Package
}

// SemanticInputWithSources collects the source catalog while enumerating the
// same reachable instances used to build the compiler input.
func (workspace Workspace) SemanticInputWithSources() (semantic.PackageInput, []SemanticSourcePackage, error) {
	sources := make([]SemanticSourcePackage, 0, len(workspace.Resolution.InstanceClasses))
	input, err := workspace.semanticInput(&sources)
	if err != nil {
		return semantic.PackageInput{}, nil, err
	}
	return input, sources, nil
}

func (workspace Workspace) semanticInput(sources *[]SemanticSourcePackage) (semantic.PackageInput, error) {
	// Match the first-entry behavior of instance and Package without rescanning
	// both catalogs for every resolved class. Rebuild for each Workspace call.
	instances, packages := workspace.semanticCatalog()
	nodePackages := make(map[string]hir.PackageID, len(workspace.Graph.Nodes))
	input := semantic.PackageInput{}
	for index, class := range workspace.Resolution.InstanceClasses {
		if len(class.Members) == 0 {
			return semantic.PackageInput{}, fmt.Errorf("workspace has an empty package instance class")
		}
		packageID := semanticPackageID(index)
		for _, member := range class.Members {
			if _, duplicate := nodePackages[member]; duplicate {
				return semantic.PackageInput{}, fmt.Errorf("workspace node %q belongs to multiple instance classes", member)
			}
			nodePackages[member] = packageID
		}
		mapping := instances[representativeNode(class)]
		if mapping == nil {
			return semantic.PackageInput{}, fmt.Errorf("workspace node %q has no package mapping", representativeNode(class))
		}
		loaded := packages[mapping.PackagePath]
		if loaded == nil {
			return semantic.PackageInput{}, fmt.Errorf("workspace package %q is missing", mapping.PackagePath)
		}
		if sources != nil {
			*sources = append(*sources, SemanticSourcePackage{ID: packageID, Package: loaded})
		}
		var entries *map[string]string
		if len(loaded.Manifest.Execution) > 0 {
			entries = &loaded.Manifest.Execution
			eligible := map[string]bool{}
			for _, file := range loaded.Sources {
				if file.Module == nil || file.Test {
					continue
				}
				for _, fn := range file.Module.Functions {
					if (fn.Public || fn.Name == "main") && len(fn.TypeParameters) == 0 && fn.Owner == "" {
						eligible[file.Module.Path+"::"+fn.Name] = true
					}
				}
			}
			for _, name := range slices.Sorted(maps.Keys(*entries)) {
				if profile := (*entries)[name]; !hir.ExecutionProfile(profile) {
					return semantic.PackageInput{}, fmt.Errorf("unknown execution profile %q for %s", profile, name)
				}
				if !eligible[name] {
					return semantic.PackageInput{}, fmt.Errorf("execution entry %q requires a non-generic export or main", name)
				}
			}
		}
		for _, file := range loaded.Sources {
			input.Files = append(input.Files, semantic.File{ExecutionContracts: loaded.Manifest.Package.Language == source.LanguageV4, Entries: entries, StrictOwnership: source.StrictOwnership(loaded.Manifest.Package.Language), BundledSDK: loaded.SourceKind == SourceKindSDK, Package: packageID, Path: file.Path, Module: file.Module, Test: file.Test})
		}
	}

	type importKey struct {
		from hir.PackageID
		path string
	}
	bindings := make(map[importKey]hir.PackageID, len(workspace.Resolution.Lookups))
	for _, lookup := range workspace.Resolution.Lookups {
		from, found := nodePackages[lookup.From]
		if !found || len(lookup.ProviderMembers) == 0 {
			return semantic.PackageInput{}, fmt.Errorf("workspace lookup %q has incomplete instance mapping", lookup.ImportPath)
		}
		to, found := nodePackages[lookup.ProviderMembers[0]]
		if !found {
			return semantic.PackageInput{}, fmt.Errorf("workspace lookup provider %q has no package id", lookup.ProviderMembers[0])
		}
		key := importKey{from: from, path: lookup.ImportPath}
		if previous, duplicate := bindings[key]; duplicate {
			if previous != to {
				return semantic.PackageInput{}, fmt.Errorf("package %d import %q resolves to multiple instances", from, lookup.ImportPath)
			}
			continue
		}
		bindings[key] = to
		input.Imports = append(input.Imports, semantic.PackageImport{FromPackage: from, ImportPath: lookup.ImportPath, ToPackage: to})
	}
	slices.SortFunc(input.Imports, func(left, right semantic.PackageImport) int {
		if left.FromPackage != right.FromPackage {
			if left.FromPackage < right.FromPackage {
				return -1
			}
			return 1
		}
		if left.ImportPath < right.ImportPath {
			return -1
		}
		if left.ImportPath > right.ImportPath {
			return 1
		}
		return 0
	})
	return input, nil
}

// PackageIdentities maps the disposable semantic PackageID assigned by SemanticInput to the exact
// PackageInstanceId of the same resolved instance class. The returned map is detached from the
// workspace and is suitable for stable interface and compiler-private artifact encoders.
func (workspace Workspace) PackageIdentities() (map[hir.PackageID]packagegraph.InstanceID, error) {
	identities := make(map[hir.PackageID]packagegraph.InstanceID, len(workspace.Resolution.InstanceClasses))
	for index, class := range workspace.Resolution.InstanceClasses {
		if len(class.Members) == 0 {
			return nil, fmt.Errorf("workspace has an empty package instance class")
		}
		packageID := semanticPackageID(index)
		if packageID == hir.DefaultPackage {
			return nil, fmt.Errorf("workspace package id overflow")
		}
		identities[packageID] = class.ID
	}
	return identities, nil
}

// PackageCoordinates maps disposable semantic package numbers to source-content-independent
// package coordinates. Coordinates are public-link namespaces, never exact source identities.
func (workspace Workspace) PackageCoordinates() (map[hir.PackageID]packagegraph.CoordinateID, error) {
	coordinates := make(map[hir.PackageID]packagegraph.CoordinateID, len(workspace.Resolution.InstanceClasses))
	if len(workspace.Resolution.InstanceClasses) == 0 {
		return coordinates, nil
	}
	// Workspace slices can change between calls. Index this snapshot only, keeping
	// the first matching node just as the previous linear lookup did.
	nodes := make(map[string]*packagegraph.Node, len(workspace.Graph.Nodes))
	for index := range workspace.Graph.Nodes {
		node := &workspace.Graph.Nodes[index]
		if nodes[node.ID] == nil {
			nodes[node.ID] = node
		}
	}
	for index, class := range workspace.Resolution.InstanceClasses {
		if len(class.Members) == 0 {
			return nil, fmt.Errorf("workspace has an empty package instance class")
		}
		node := nodes[representativeNode(class)]
		if node == nil {
			return nil, fmt.Errorf("workspace graph node %q is missing", representativeNode(class))
		}
		coordinate, err := packagegraph.ComputeCoordinateID(packagegraph.CoordinateOf(node.Identity))
		if err != nil {
			return nil, fmt.Errorf("compute package %q coordinate: %w", node.ID, err)
		}
		coordinates[semanticPackageID(index)] = coordinate
	}
	return coordinates, nil
}

// SemanticPackages returns one detached metadata record per resolved instance class, in the exact
// package-number order used by SemanticInput. Dependencies are direct, sorted, and deduplicated.
func (workspace Workspace) SemanticPackages() ([]SemanticPackage, error) {
	nodePackages := make(map[string]hir.PackageID, len(workspace.Graph.Nodes))
	for index, class := range workspace.Resolution.InstanceClasses {
		if len(class.Members) == 0 {
			return nil, fmt.Errorf("workspace has an empty package instance class")
		}
		packageID := semanticPackageID(index)
		if packageID == hir.DefaultPackage {
			return nil, fmt.Errorf("workspace package id overflow")
		}
		for _, member := range class.Members {
			if _, duplicate := nodePackages[member]; duplicate {
				return nil, fmt.Errorf("workspace node %q belongs to multiple instance classes", member)
			}
			nodePackages[member] = packageID
		}
	}

	// Build per-call indexes: Workspace exposes mutable slices, so retaining these
	// between calls could return stale metadata. Preserve first-match lookup order.
	instances, packages := workspace.semanticCatalog()
	nodes := make(map[string]*packagegraph.Node, len(workspace.Graph.Nodes))
	for index := range workspace.Graph.Nodes {
		node := &workspace.Graph.Nodes[index]
		if nodes[node.ID] == nil {
			nodes[node.ID] = node
		}
	}
	dependenciesByOwner := make(map[hir.PackageID][]string)
	for _, dependency := range workspace.Graph.Dependencies {
		if owner, found := nodePackages[dependency.Owner]; found {
			dependenciesByOwner[owner] = append(dependenciesByOwner[owner], dependency.Target)
		}
	}

	result := make([]SemanticPackage, 0, len(workspace.Resolution.InstanceClasses))
	for index, class := range workspace.Resolution.InstanceClasses {
		packageID := semanticPackageID(index)
		mapping := instances[representativeNode(class)]
		if mapping == nil {
			return nil, fmt.Errorf("workspace node %q has no package mapping", representativeNode(class))
		}
		loaded := packages[mapping.PackagePath]
		if loaded == nil {
			return nil, fmt.Errorf("workspace package %q is missing", mapping.PackagePath)
		}
		node := nodes[representativeNode(class)]
		if node == nil {
			return nil, fmt.Errorf("workspace graph node %q is missing", representativeNode(class))
		}
		for _, member := range class.Members[1:] {
			other := instances[member]
			if other == nil || other.PackagePath != mapping.PackagePath || !slices.Equal(other.Features, mapping.Features) {
				return nil, fmt.Errorf("workspace instance class %s has inconsistent package mappings", class.ID)
			}
		}

		dependencySet := make(map[hir.PackageID]struct{})
		for _, targetNode := range dependenciesByOwner[packageID] {
			target, found := nodePackages[targetNode]
			if !found {
				return nil, fmt.Errorf("workspace dependency target %q has no package id", targetNode)
			}
			if target == packageID {
				return nil, fmt.Errorf("workspace package %d depends on itself", packageID)
			}
			dependencySet[target] = struct{}{}
		}
		dependencies := make([]hir.PackageID, 0, len(dependencySet))
		for dependency := range dependencySet {
			dependencies = append(dependencies, dependency)
		}
		slices.Sort(dependencies)
		coordinate, err := packagegraph.ComputeCoordinateID(packagegraph.CoordinateOf(node.Identity))
		if err != nil {
			return nil, fmt.Errorf("compute package %q coordinate: %w", node.ID, err)
		}
		result = append(result, SemanticPackage{
			ID: packageID, PackageUID: loaded.Manifest.Package.UID, Name: loaded.Manifest.Package.Name,
			Version: loaded.Manifest.Package.Version, Language: loaded.Manifest.Package.Language,
			Instance: class.ID, Coordinate: coordinate, Path: mapping.PackagePath, Source: loaded.Digest,
			SourceKind: loaded.SourceKind, RuntimeABI: loaded.RuntimeABI,
			Features: slices.Clone(mapping.Features), Role: node.Role, Dependencies: dependencies,
		})
	}
	return result, nil
}

// SemanticFiles computes detached exact file identities only for consumers that explicitly need
// source-integrity metadata. The ordinary SemanticPackages/cache path pays no per-file Atlas hash
// cost. Feature instances reuse identities only within this call, never across source edits.
func (workspace Workspace) SemanticFiles() ([]SemanticFile, error) {
	result := make([]SemanticFile, 0)
	if len(workspace.Resolution.InstanceClasses) == 0 {
		return result, nil
	}
	// Index only this call's mutable catalogs, preserving first-match behavior.
	// File identity reuse below still revalidates source bytes on every call.
	instances, packages := workspace.semanticCatalog()
	fileRanges := make(map[string][2]int)
	for index, class := range workspace.Resolution.InstanceClasses {
		if len(class.Members) == 0 {
			return nil, fmt.Errorf("workspace has an empty package instance class")
		}
		packageID := semanticPackageID(index)
		if packageID == hir.DefaultPackage {
			return nil, fmt.Errorf("workspace package id overflow")
		}
		mapping := instances[representativeNode(class)]
		if mapping == nil {
			return nil, fmt.Errorf("workspace node %q has no package mapping", representativeNode(class))
		}
		if span, found := fileRanges[mapping.PackagePath]; found {
			for fileIndex := span[0]; fileIndex < span[1]; fileIndex++ {
				file := result[fileIndex]
				file.Package = packageID
				result = append(result, file)
			}
			continue
		}
		loaded := packages[mapping.PackagePath]
		if loaded == nil {
			return nil, fmt.Errorf("workspace package %q is missing", mapping.PackagePath)
		}
		digestFiles := make([]packagecontent.File, 0, len(loaded.Sources))
		for _, sourceFile := range loaded.Sources {
			digestFiles = append(digestFiles, packagecontent.File{Path: sourceFile.Path, Bytes: sourceFile.Bytes})
		}
		currentDigest, err := packagecontent.Compute(digestFiles)
		if err != nil {
			return nil, fmt.Errorf("recompute workspace package %q source identity: %w", mapping.PackagePath, err)
		}
		if currentDigest != loaded.Digest {
			return nil, fmt.Errorf("workspace package %q source bytes changed after validation", mapping.PackagePath)
		}
		firstFile := len(result)
		for _, sourceFile := range loaded.Sources {
			kind := SemanticFileSource
			if sourceFile.Test {
				kind = SemanticFileTest
			}
			digest, lineMap := packagecontent.ComputeFileIdentities(sourceFile.Bytes)
			result = append(result, SemanticFile{
				Package: packageID, Path: sourceFile.Path, Digest: digest, LineMap: lineMap, Kind: kind,
			})
		}
		fileRanges[mapping.PackagePath] = [2]int{firstFile, len(result)}
	}
	slices.SortFunc(result, func(left, right SemanticFile) int {
		if value := cmp.Compare(left.Package, right.Package); value != 0 {
			return value
		}
		return cmp.Compare(left.Path, right.Path)
	})
	for index, file := range result {
		if file.Package == hir.DefaultPackage || file.Path == "" || file.Digest == ([32]byte{}) || file.LineMap == ([32]byte{}) ||
			file.Kind != SemanticFileSource && file.Kind != SemanticFileTest {
			return nil, fmt.Errorf("workspace has invalid semantic file metadata")
		}
		if index > 0 && result[index-1].Package == file.Package && result[index-1].Path == file.Path {
			return nil, fmt.Errorf("workspace package %d repeats semantic file %q", file.Package, file.Path)
		}
	}
	return result, nil
}

func (workspace Workspace) instance(nodeID string) (Instance, bool) {
	for _, instance := range workspace.Instances {
		if instance.NodeID == nodeID {
			return instance, true
		}
	}
	return Instance{}, false
}

// RootPackageID returns the disposable semantic package number assigned to the one root graph
// instance. It is valid only for this Workspace value and must not enter a lockfile or ABI name.
func (workspace Workspace) RootPackageID() (hir.PackageID, error) {
	rootNode := ""
	for _, node := range workspace.Graph.Nodes {
		if node.Role != packagegraph.RoleRoot {
			continue
		}
		if rootNode != "" {
			return hir.DefaultPackage, fmt.Errorf("workspace has multiple root graph nodes")
		}
		rootNode = node.ID
	}
	if rootNode == "" {
		return hir.DefaultPackage, fmt.Errorf("workspace has no root graph node")
	}
	for index, class := range workspace.Resolution.InstanceClasses {
		if slices.Contains(class.Members, rootNode) {
			return semanticPackageID(index), nil
		}
	}
	return hir.DefaultPackage, fmt.Errorf("workspace root graph node has no instance class")
}

// PackageID returns the disposable semantic package number for one exact local package path. A
// package used through multiple resolved feature instances is intentionally ambiguous.
func (workspace Workspace) PackageID(packagePath string) (hir.PackageID, error) {
	matchingNodes := make(map[string]struct{})
	// Only retain nodes for this path. Walking backwards lets earlier catalog
	// entries override later duplicates, matching instance's first-match rule.
	for index := len(workspace.Instances) - 1; index >= 0; index-- {
		mapping := &workspace.Instances[index]
		if mapping.PackagePath == packagePath {
			matchingNodes[mapping.NodeID] = struct{}{}
		} else {
			delete(matchingNodes, mapping.NodeID)
		}
	}
	var result hir.PackageID
	for index, class := range workspace.Resolution.InstanceClasses {
		if len(class.Members) == 0 {
			return hir.DefaultPackage, fmt.Errorf("workspace has an empty package instance class")
		}
		if _, found := matchingNodes[representativeNode(class)]; !found {
			continue
		}
		if result != hir.DefaultPackage {
			return hir.DefaultPackage, fmt.Errorf("workspace package %q has multiple resolved instances", packagePath)
		}
		result = semanticPackageID(index)
	}
	if result == hir.DefaultPackage {
		return hir.DefaultPackage, fmt.Errorf("workspace package %q is not root-reachable", packagePath)
	}
	return result, nil
}

// RootReachableLocalPackagePaths returns every exact local package path that contributes one
// unambiguous resolved instance to the current production graph. Paths are ordered by stable
// manifest package UID so callers do not inherit loader or graph traversal order.
func (workspace Workspace) RootReachableLocalPackagePaths() ([]string, error) {
	// Resolve catalogs once instead of scanning them for every class and every
	// sort comparison. Preserve first matches and rebuild after Workspace edits.
	instances, packages := workspace.semanticCatalog()
	counts := make(map[string]int)
	for _, class := range workspace.Resolution.InstanceClasses {
		if len(class.Members) == 0 {
			return nil, fmt.Errorf("workspace has an empty package instance class")
		}
		mapping := instances[representativeNode(class)]
		if mapping == nil {
			return nil, fmt.Errorf("workspace instance class %q has no package mapping", class.ID)
		}
		loaded := packages[mapping.PackagePath]
		if loaded == nil {
			return nil, fmt.Errorf("workspace package %q is missing", mapping.PackagePath)
		}
		if loaded.SourceKind == SourceKindLocal {
			counts[mapping.PackagePath]++
		}
	}
	paths := make([]string, 0, len(counts))
	for packagePath, count := range counts {
		if count != 1 {
			return nil, fmt.Errorf("workspace package %q has multiple resolved instances", packagePath)
		}
		paths = append(paths, packagePath)
	}
	slices.SortFunc(paths, func(left, right string) int {
		leftPackage := packages[left]
		rightPackage := packages[right]
		if compared := strings.Compare(leftPackage.Manifest.Package.UID, rightPackage.Manifest.Package.UID); compared != 0 {
			return compared
		}
		return strings.Compare(left, right)
	})
	return paths, nil
}

// DiagnosticSource resolves one build-local semantic span back to a host-path-free workspace path
// and immutable source bytes.
func (workspace Workspace) DiagnosticSource(packageID hir.PackageID, sourcePath string) (string, []byte, bool) {
	pkg, file, found := workspace.diagnosticSource(packageID, sourcePath)
	if !found {
		return "", nil, false
	}
	display := file.Path
	if pkg.Path != "." {
		display = pkg.Path + "/" + file.Path
	}
	return display, slices.Clone(file.Bytes), true
}

// DiagnosticLocalSource locates an existing local file in the analyzed
// workspace. The size is from the analyzed bytes, without reopening the file.
func (workspace Workspace) DiagnosticLocalSource(span hir.Span) (absolute string, size int) {
	pkg, file, found := workspace.diagnosticSource(span.SourceFile())
	if !found || pkg.SourceKind != SourceKindLocal {
		return "", 0
	}
	return pkg.LocalSourcePath(file.Path), len(file.Bytes)
}

// LocalSourcePath expands a validated package-relative local source path for
// diagnostic consumers, including editor overlays that need not be on disk.
func (pkg Package) LocalSourcePath(path string) string {
	return filepath.Join(pkg.SourceRoot, filepath.FromSlash(path))
}

func (workspace Workspace) diagnosticSource(packageID hir.PackageID, sourcePath string) (Package, SourceFile, bool) {
	index := semanticClassIndex(packageID)
	if index < 0 || index >= len(workspace.Resolution.InstanceClasses) {
		return Package{}, SourceFile{}, false
	}
	class := workspace.Resolution.InstanceClasses[index]
	if len(class.Members) == 0 {
		return Package{}, SourceFile{}, false
	}
	mapping, found := workspace.instance(representativeNode(class))
	if !found {
		return Package{}, SourceFile{}, false
	}
	loaded, found := workspace.Package(mapping.PackagePath)
	if !found {
		return Package{}, SourceFile{}, false
	}
	for _, file := range loaded.Sources {
		if file.Path != sourcePath {
			continue
		}
		return loaded, file, true
	}
	return Package{}, SourceFile{}, false
}
