package cli

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const checkCachePath = "build/fairyc-check-cache-v1"

func checkWorkspaceWithCache(workspace workspaceloader.Workspace, state *stableBuildState) (compiler.Result, error) {
	prepared, err := workspacecompiler.Prepare(workspace)
	if err != nil {
		return compiler.Result{}, err
	}
	return checkPreparedWithReport(prepared, state)
}

func checkPreparedWorkspaceWithCache(prepared workspacecompiler.PreparedWorkspace) (compiler.Result, error) {
	return checkPreparedWithReport(prepared, nil)
}

func checkPreparedWithReport(prepared workspacecompiler.PreparedWorkspace, state *stableBuildState) (compiler.Result, error) {
	if result, ok := checkWorkspaceFromCache(prepared); ok {
		if state != nil {
			state.packages = &result.Cache
		}
		return result.Compiler, nil
	}
	return prepared.Check()
}

func checkWorkspaceFromCache(prepared workspacecompiler.PreparedWorkspace) (workspacecompiler.Result, bool) {
	workspace := prepared.Workspace()
	id, err := cdriver.HostNativeTarget()
	if err != nil || checkCacheOverlapsSources(workspace) {
		return workspacecompiler.Result{}, false
	}
	root, err := os.OpenRoot(workspace.Root)
	if err != nil {
		return workspacecompiler.Result{}, false
	}
	defer root.Close()
	if info, err := root.Lstat("build"); (err == nil && !info.IsDir()) || (err != nil && !os.IsNotExist(err)) {
		return workspacecompiler.Result{}, false
	}
	session, err := openWorkspaceCacheSession(root, workspaceCacheOptions{
		target: id, cacheDirectory: checkCachePath,
		cacheEntries: 256, cacheBytes: 64 << 20, maxRecordBytes: 8 << 20,
		maxArtifactBytes: 2 << 20, tempMaxAge: 24 * time.Hour,
	}, workspacecompiler.PersistentConfiguration{
		ResolveCompilerBuild: buildidentity.Current, SkipIncompleteLookups: true, ReusePartial: true, DeferMixedPublication: true,
	})
	if err != nil {
		return workspacecompiler.Result{}, false
	}
	result, checkErr := session.CheckPrepared(prepared)
	_ = session.Close() // Cache cleanup cannot invalidate a finished compilation.
	return result, checkErr == nil
}

func checkCacheOverlapsSources(workspace workspaceloader.Workspace) bool {
	cache := filepath.Join(workspace.Root, filepath.FromSlash(checkCachePath))
	overlaps := func(directory string) bool {
		above := func(parent, child string) bool {
			relative, err := filepath.Rel(strings.ToLower(parent), strings.ToLower(child))
			return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
		}
		return above(directory, cache) || above(cache, directory)
	}
	for _, pkg := range workspace.Packages {
		if pkg.SourceKind == workspaceloader.SourceKindLocal &&
			(overlaps(pkg.SourceRoot) || (pkg.Path != "." && overlaps(pkg.Directory))) {
			return true
		}
	}
	return false
}

// Once final-image reuse has missed, small single-package edits seldom
// amortize creating a second cache. Honor existing check cache sessions.
func preferDirectCheck(w workspaceloader.Workspace) bool {
	const maxBytes = 128 << 10
	size := 0
	for _, pkg := range w.Packages {
		if pkg.SourceKind == workspaceloader.SourceKindSDK {
			continue
		}
		if pkg.Path != "." {
			return false
		}
		for _, file := range pkg.Sources {
			size += len(file.Bytes)
			if size > maxBytes {
				return false
			}
		}
	}
	_, err := os.Lstat(filepath.Join(w.Root, checkCachePath))
	return os.IsNotExist(err)
}
