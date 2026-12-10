package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// CreateStaging replaces random-name generation and exclusive file creation
// together. File operations are relative to the opened output directory.
// Nil hooks retain the host operations and Background context.
// Cancellation is cooperative; cleanup still runs after cancellation.
type buildPublicationOptions struct {
	Context       context.Context
	Mode          fs.FileMode
	CreateStaging func(*os.Root, string) (string, *os.File, error)
	Promote       func(*os.Root, string, string, bool) error
	Remove        func(*os.Root, string) error
}

func buildPublicationPolicy(options []buildPublicationOptions) (buildPublicationOptions, error) {
	if len(options) > 1 {
		return buildPublicationOptions{}, fmt.Errorf("build publication accepts at most one options value")
	}
	var selected buildPublicationOptions
	if len(options) == 1 {
		selected = options[0]
	}
	if selected.Context == nil {
		selected.Context = context.Background()
	}
	if selected.Mode == 0 {
		selected.Mode = 0o700
	}
	if selected.CreateStaging == nil {
		selected.CreateStaging = createBuildStagingFile
	}
	if selected.Promote == nil {
		selected.Promote = func(root *os.Root, temporary, final string, replace bool) error {
			if replace {
				return root.Rename(temporary, final)
			}
			return root.Link(temporary, final)
		}
	}
	if selected.Remove == nil {
		selected.Remove = (*os.Root).Remove
	}
	return selected, nil
}

func publishBuildArtifactWithOptions(sourceRoot, relativePath string, contents []byte, replace bool, options ...buildPublicationOptions) (err error) {
	policy, err := buildPublicationPolicy(options)
	if err != nil {
		return err
	}
	ctx := policy.Context
	published := false
	defer func() {
		cancellation := errors.Join(ctx.Err(), context.Cause(ctx))
		if cancellation != nil && published {
			cancellation = fmt.Errorf("output %q was published before cancellation: %w", relativePath, cancellation)
		}
		err = errors.Join(err, cancellation)
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := validateBuildOutput(relativePath); err != nil {
		return err
	}
	if len(contents) == 0 {
		return fmt.Errorf("refusing to write an empty executable")
	}
	workspace, err := os.OpenRoot(sourceRoot)
	if err != nil {
		return fmt.Errorf("open source root for build output: %w", err)
	}
	defer workspace.Close()
	parent := path.Dir(relativePath)
	root, err := openBuildOutputParent(workspace, parent)
	if err != nil {
		return fmt.Errorf("open build output directory %q: %w", parent, err)
	}
	defer root.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	temporaryPath, file, err := policy.CreateStaging(root, ".")
	if err != nil {
		return err
	}
	if file == nil {
		return fmt.Errorf("build staging file handle is missing")
	}
	stagingExists := true
	defer func() {
		if stagingExists {
			if cleanupErr := policy.Remove(root, temporaryPath); cleanupErr != nil && !errors.Is(cleanupErr, fs.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf("remove staged build output %q: %w", path.Join(parent, filepath.ToSlash(temporaryPath)), cleanupErr))
			}
		}
	}()
	defer file.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := bytes.NewReader(contents).WriteTo(file); err != nil {
		return fmt.Errorf("write staged build output: %w", err)
	}
	if err := file.Chmod(policy.Mode); err != nil {
		return fmt.Errorf("set staged build output mode: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync staged build output: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close staged build output: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := policy.Promote(root, temporaryPath, path.Base(relativePath), replace); err != nil {
		if replace {
			return fmt.Errorf("replace build output %q: %w", relativePath, err)
		}
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("build output %q already exists; refusing to overwrite it", relativePath)
		}
		return fmt.Errorf("promote build output %q: %w", relativePath, err)
	}
	published = true
	if replace {
		stagingExists = false
		return nil
	}
	if err := policy.Remove(root, temporaryPath); err != nil {
		// Promotion is the commit point. The final name may already belong to
		// another publisher; deleting it cannot safely roll back our own link.
		return fmt.Errorf("remove staged build output after promotion; final output retained: %w", err)
	}
	stagingExists = false
	return nil
}

// parent is the directory portion of a path accepted by validateBuildOutput.
// Keep each lookup relative to its verified parent so publication never
// resolves the checked directory names again.
func openBuildOutputParent(workspace *os.Root, parent string) (*os.Root, error) {
	directory := workspace
	for component := range strings.SplitSeq(parent, "/") {
		next, err := openBuildOutputDirectory(directory, component)
		if directory != workspace {
			directory.Close()
		}
		if err != nil {
			return nil, err
		}
		directory = next
	}
	return directory, nil
}

func openBuildOutputDirectory(root *os.Root, name string) (*os.Root, error) {
	if err := root.Mkdir(name, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() {
		return nil, fmt.Errorf("output component %q must be a directory without links", name)
	}
	directory, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := directory.Stat(".")
	if err != nil {
		directory.Close()
		return nil, err
	}
	if !os.SameFile(before, after) {
		directory.Close()
		return nil, fmt.Errorf("output directory %q changed while opening it", name)
	}
	return directory, nil
}
