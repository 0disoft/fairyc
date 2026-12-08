package workspaceloader

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Count all entries, including ignored files and empty directories. The source
// count/byte guards alone do not bound directory enumeration before filtering.
const MaxSourceEntries = 100_000
const sourceDirectoryBatch = 128

func walkSourceTree(root fs.FS, budget *limits, maximum int, visit fs.WalkDirFunc) error {
	if err := chargeSourceEntries(budget, maximum, 1); err != nil {
		return err
	}
	info, err := fs.Stat(root, ".")
	if err != nil {
		return visit(".", nil, err)
	}
	var walk func(string, fs.DirEntry) error
	walk = func(name string, entry fs.DirEntry) error {
		if err := visit(name, entry, nil); err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		entries, err := readSourceEntries(root, name, budget, maximum)
		if err != nil {
			return visit(name, entry, err)
		}
		for _, child := range entries {
			if err := walk(path.Join(name, child.Name()), child); err != nil {
				if err == fs.SkipDir {
					if child.IsDir() {
						continue
					}
					return nil
				}
				return err
			}
		}
		return nil
	}
	err = walk(".", fs.FileInfoToDirEntry(info))
	if err == fs.SkipAll || err == fs.SkipDir {
		return nil
	}
	return err
}

func readSourceEntries(root fs.FS, name string, budget *limits, maximum int) (entries []fs.DirEntry, err error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	directory, ok := file.(fs.ReadDirFile)
	if !ok {
		return nil, fmt.Errorf("source directory does not support bounded enumeration")
	}
	for {
		if budget.ctx != nil {
			if err := budget.ctx.Err(); err != nil {
				return nil, err
			}
		}
		batch, readErr := directory.ReadDir(min(sourceDirectoryBatch, max(1, maximum-budget.entries+1)))
		if err := chargeSourceEntries(budget, maximum, len(batch)); err != nil {
			return nil, err
		}
		entries = append(entries, batch...)
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	// Match WalkDir's lexical diagnostic order, with a bounded entry catalog.
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

func chargeSourceEntries(budget *limits, maximum, count int) error {
	if budget.ctx != nil {
		if err := budget.ctx.Err(); err != nil {
			return err
		}
	}
	if count > maximum-budget.entries {
		return &LoadError{Reason: ReasonSourceLimit, Detail: fmt.Sprintf("workspace exceeds %d filesystem entries", maximum)}
	}
	budget.entries += count
	return nil
}

func packageSourcePaths(sourceBoundary *os.Root, packagePath, sourceRoot string, budget *limits) ([]string, map[string]string, error) {
	var relativePaths []string
	foldedPaths := make(map[string]string)
	err := walkSourceTree(sourceBoundary.FS(), budget, MaxSourceEntries, func(relativeName string, entry fs.DirEntry, walkErr error) error {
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
		return nil, nil, normalizeLoadError(ReasonSourceRoot, packagePath, err)
	}
	return relativePaths, foldedPaths, nil
}
