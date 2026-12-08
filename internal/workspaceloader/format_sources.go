package workspaceloader

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/source"
)

// VisitFormatSources reads the local source catalog in workspace-relative order.
// Discovery does not parse Fairy source, resolve dependencies, or read the lock.
func VisitFormatSources(root string, exclude func(*os.Root, projectmanifest.Manifest) (map[string]bool, error),
	visit func(path string, contents []byte) error,
) error {
	workspaceRoot, err := resolveRoot(root)
	if err != nil {
		return err
	}
	boundary, err := openWorkspaceRoot(workspaceRoot)
	if err != nil {
		return err
	}
	defer boundary.Close()
	manifest, err := readManifest(boundary, workspaceRoot, ".")
	if err != nil {
		return err
	}
	if len(manifest.Workspace.Members)+1 > MaxPackages {
		return &LoadError{Reason: ReasonPath, Detail: fmt.Sprintf("workspace exceeds %d packages", MaxPackages)}
	}
	if err := rejectOverlappingMembers(manifest.Workspace.Members); err != nil {
		return err
	}
	excludedMembers, err := exclude(boundary, manifest)
	if err != nil {
		return err
	}

	budget := limits{root: boundary}
	directories := newDirectoryResolver()
	directories.budget, directories.root = &budget, boundary
	sourceRoots := make(map[string]string)
	for _, member := range append([]string{"."}, manifest.Workspace.Members...) {
		if excludedMembers[member] {
			continue
		}
		pkg := manifest
		directory := workspaceRoot
		if member != "." {
			directory, err = directories.resolve(workspaceRoot, member)
			if err != nil {
				return err
			}
			pkg, err = readManifest(boundary, directory, member)
			if err != nil {
				return err
			}
			if pkg.Workspace.Present {
				return &LoadError{Reason: ReasonNestedWorkspace, Path: member, Detail: "member manifests cannot declare [workspace]"}
			}
		}
		sourceRoot, err := directories.resolve(directory, pkg.Package.Source)
		if err != nil {
			return err
		}
		sourceRoots[sourceRoot] = member
		testRoot, present, err := optionalExactDirectory(&budget, directory, TestSourceDirectory)
		if err != nil {
			return err
		}
		if present {
			sourceRoots[testRoot] = member
		}
	}

	// Overlapping local source and test roots can name the same file. Report it once.
	var paths []string
	seen := make(map[string]bool)
	roots := make([]string, 0, len(sourceRoots))
	for directory := range sourceRoots {
		roots = append(roots, directory)
	}
	slices.Sort(roots)
	for _, directory := range roots {
		child, err := openSourceBoundary(&budget, directory)
		if err != nil {
			return err
		}
		relativePaths, _, err := packageSourcePaths(child, sourceRoots[directory], directory, &budget)
		closeErr := child.Close()
		if err := errors.Join(err, closeErr); err != nil {
			return err
		}
		for _, relative := range relativePaths {
			name, err := relativeToRoot(boundary, filepath.Join(directory, filepath.FromSlash(relative)))
			if err != nil {
				return err
			}
			name = filepath.ToSlash(name)
			if !seen[name] {
				seen[name] = true
				paths = append(paths, name)
			}
		}
	}
	slices.Sort(paths)
	maximum := source.DefaultLimits().MaxBytes
	for _, name := range paths {
		contents, err := readBoundedRootFile(boundary, filepath.FromSlash(name), maximum)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		budget.bytes += int64(len(contents))
		if budget.bytes > MaxSourceBytes {
			return &LoadError{Reason: ReasonSourceLimit, Detail: fmt.Sprintf("workspace exceeds %d source bytes", MaxSourceBytes)}
		}
		if err := visit(name, contents); err != nil {
			return err
		}
	}
	return nil
}
