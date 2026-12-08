package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// Review and publication use the same stage. It is a sibling of the output so
// committing the reviewed tree never requires a copy or crosses a filesystem.
type registryReviewWorkspacePublication struct {
	parent    *os.Root
	stage     *os.Root
	stageInfo os.FileInfo
	stageName string
	output    string
	published bool
}

func reviewPathsOverlap(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func prepareRegistryReviewWorkspace(original *os.Root, workspace workspaceloader.Workspace, output string, native []registryReviewNativeFile) (*registryReviewWorkspacePublication, error) {
	if _, err := cdriver.HostNativeTarget(); err != nil {
		return nil, err
	}
	for _, file := range native {
		if reviewPathsOverlap(output, file.evidence.Path) {
			return nil, fmt.Errorf("reviewed workspace output overlaps native input %q", file.evidence.Path)
		}
	}
	if reviewPathsOverlap(output, packagesource.CachePath) {
		return nil, fmt.Errorf("reviewed workspace output overlaps the package source cache")
	}
	for _, pkg := range workspace.Packages {
		if pkg.SourceKind == workspaceloader.SourceKindLocal &&
			(reviewPathsOverlap(output, path.Join(pkg.Path, pkg.Manifest.Package.Source)) ||
				pkg.Path != "." && reviewPathsOverlap(output, pkg.Path)) {
			return nil, fmt.Errorf("reviewed workspace output overlaps package %q", pkg.Path)
		}
	}
	parent, err := openBuildOutputParent(original, path.Dir(output))
	if err != nil {
		return nil, err
	}
	publication := &registryReviewWorkspacePublication{parent: parent, output: output}
	if _, err := parent.Lstat(path.Base(output)); !errors.Is(err, os.ErrNotExist) {
		publication.close()
		if err == nil {
			return nil, fmt.Errorf("reviewed workspace output %q already exists", output)
		}
		return nil, err
	}
	publication.stageName = ".fairyc-review-" + strings.ToLower(rand.Text())
	if err := parent.Mkdir(publication.stageName, 0o700); err != nil {
		publication.close()
		return nil, err
	}
	publication.stageInfo, err = parent.Lstat(publication.stageName)
	if err == nil {
		publication.stage, err = parent.OpenRoot(publication.stageName)
	}
	if err != nil {
		publication.close()
		return nil, err
	}
	opened, err := publication.stage.Stat(".")
	if err != nil || !publication.stageInfo.IsDir() || !os.SameFile(publication.stageInfo, opened) {
		publication.close()
		return nil, fmt.Errorf("review workspace stage changed while opening it")
	}
	return publication, nil
}

func (publication *registryReviewWorkspacePublication) close() {
	if publication.stage != nil {
		_ = publication.stage.Close()
	}
	if !publication.published && publication.stageInfo != nil {
		if info, err := publication.parent.Lstat(publication.stageName); err == nil && os.SameFile(info, publication.stageInfo) {
			_ = publication.parent.RemoveAll(publication.stageName)
		}
	}
	_ = publication.parent.Close()
}

func (publication *registryReviewWorkspacePublication) publish(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := publication.parent.Lstat(publication.stageName)
	if err != nil || !os.SameFile(current, publication.stageInfo) {
		return fmt.Errorf("review workspace stage changed before publication")
	}
	if err := publication.stage.Close(); err != nil {
		return err
	}
	publication.stage = nil
	directory, err := publication.parent.Open(".")
	if err != nil {
		return err
	}
	defer directory.Close()
	if err := renameReviewWorkspace(directory, publication.stageName, path.Base(publication.output)); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("reviewed workspace output %q already exists", publication.output)
		}
		return fmt.Errorf("publish reviewed workspace %q: %w", publication.output, err)
	}
	publication.published = true
	return nil
}
