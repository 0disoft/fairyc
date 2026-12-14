package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// Rebuild a standalone source package in isolation. No build scripts or user
// programs run during conversion. Preserve the original files before writing.
func migrateV2(ctx context.Context, path string, write bool, out, stderr io.Writer) int {
	root, err := os.OpenRoot(path)
	if err != nil {
		return packageFailure(stderr, err)
	}
	defer root.Close()
	temp, err := os.MkdirTemp("", "fairyc-migrate-")
	if err != nil {
		return packageFailure(stderr, err)
	}
	defer os.RemoveAll(temp)
	original, err := workspaceloader.LoadContext(ctx, path)
	if err != nil {
		return pipelineFailure(stderr, err)
	}
	before, code := migrationFunctions(original, stderr)
	if code != ExitSuccess {
		return code
	}
	edits, tests, err := stageV2(root, temp)
	if err != nil {
		return packageFailure(stderr, err)
	}
	staged, err := workspaceloader.Load(temp)
	if err != nil {
		return packageFailure(stderr, err)
	}
	after, code := migrationFunctions(staged, stderr)
	if code != ExitSuccess {
		return code
	}
	if !slices.EqualFunc(before, after, func(a, b mir.Function) bool {
		return a.Name == b.Name && a.ResultType == b.ResultType && slices.Equal(a.ParameterTypes, b.ParameterTypes) && slices.Equal(a.Effects, b.Effects)
	}) {
		return packageFailure(stderr, fmt.Errorf("migration changed verified function signatures or effects"))
	}
	if tests {
		if code := runStableTest(ctx, []string{"--list"}, temp, strings.NewReader(""), io.Discard, stderr); code != ExitSuccess {
			return code
		}
	}
	doc, err := lockfile.FromWorkspace(staged)
	if err != nil {
		return packageFailure(stderr, err)
	}
	next, err := lockfile.Marshal(doc)
	if err != nil {
		return packageFailure(stderr, err)
	}
	old, err := migrationRead(root, lockfile.FileName, lockfile.MaxBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return packageFailure(stderr, err)
	}
	edits = append(edits, migrationEdit{lockfile.FileName, old, next})
	for _, edit := range edits {
		if _, err := fmt.Fprintln(out, "update", edit.Path); err != nil {
			return outputError(stderr)
		}
	}
	if !write {
		return ExitFormattingDifference
	}
	if err := publishV2(ctx, root, edits); err != nil {
		return packageFailure(stderr, err)
	}
	if _, err := fmt.Fprintln(out, "converted to language 22, originals in .fairyc-v1-backup; run fairyc prepare --all"); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func stageV2(root *os.Root, temp string) ([]migrationEdit, bool, error) {
	manifest, err := migrationRead(root, projectmanifest.FileName, projectmanifest.MaxBytes)
	if err != nil {
		return nil, false, err
	}
	old, err := projectmanifest.Parse(manifest)
	if err != nil {
		return nil, false, err
	}
	if old.Package.Language != sdkstdlib.LanguageRevision || old.Package.Source != "src" || len(old.Dependencies) > 0 || len(old.Workspace.Members) > 0 || bytes.Count(manifest, []byte(sdkstdlib.LanguageRevision)) != 1 {
		return nil, false, fmt.Errorf("expected a standalone language 21 package with src/ and no dependencies")
	}
	next := bytes.Replace(manifest, []byte(sdkstdlib.LanguageRevision), []byte(source.LanguageV2), 1)
	edits := []migrationEdit{{projectmanifest.FileName, manifest, next}}
	tests := false
	total := 0
	for _, dir := range []string{"src", "tests"} {
		err := fs.WalkDir(root.FS(), dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				if name == "tests" && errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if entry.Type()&fs.ModeSymlink != 0 {
				return fmt.Errorf("cannot migrate symlink %s", name)
			}
			if entry.IsDir() || !strings.HasSuffix(name, ".fy") {
				return nil
			}
			data, err := migrationRead(root, name, int64(source.DefaultLimits().MaxBytes))
			if err != nil {
				return err
			}
			total += len(data)
			if total > 32<<20 || len(edits) > 4096 {
				return fmt.Errorf("migration input exceeds package budget")
			}
			relative := strings.TrimPrefix(name, "src/")
			converted, err := frontend.MigrateV2(source.NewFile(relative, data))
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			tests = tests || dir == "tests"
			edits = append(edits, migrationEdit{name, data, converted})
			return nil
		})
		if err != nil {
			return nil, false, err
		}
	}
	for _, edit := range edits {
		name := filepath.Join(temp, edit.Path)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return nil, false, err
		}
		if err := os.WriteFile(name, edit.After, 0600); err != nil {
			return nil, false, err
		}
	}
	return edits, tests, nil
}

func publishV2(ctx context.Context, root *os.Root, edits []migrationEdit) error {
	const backup = ".fairyc-v1-backup"
	if err := root.Mkdir(backup, 0700); err != nil {
		return err
	}
	for _, e := range edits {
		if e.Before == nil {
			continue
		}
		name := filepath.Join(backup, e.Path)
		if err := root.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		if err := writeMigrationFile(root, name, bytes.NewReader(e.Before), root.Link); err != nil {
			return err
		}
	}
	for i, e := range edits {
		current, err := migrationRead(root, e.Path, int64(len(e.Before)))
		if e.Before == nil {
			if errors.Is(err, fs.ErrNotExist) {
				err = nil
			} else if err == nil {
				err = fmt.Errorf("unexpected new file at %s", e.Path)
			}
		}
		if err == nil && !bytes.Equal(current, e.Before) {
			err = fmt.Errorf("migration conflict at %s", e.Path)
		}
		if err == nil {
			err = ctx.Err()
		}
		last := i - 1
		if err == nil {
			last = i
			if e.Before == nil {
				err = writeMigrationFile(root, e.Path, bytes.NewReader(e.After), root.Link)
			} else {
				err = replaceMigrationFile(root, e.Path, e.After)
			}
		}
		if err == nil {
			continue
		}
		for j := last; j >= 0; j-- {
			prev := edits[j]
			data, readErr := migrationRead(root, prev.Path, int64(len(prev.After)))
			if readErr == nil && bytes.Equal(data, prev.After) {
				err = errors.Join(err, replaceMigrationFile(root, prev.Path, prev.Before))
			}
		}
		return fmt.Errorf("originals retained in %s: %w", backup, err)
	}
	return nil
}

func migrationFunctions(w workspaceloader.Workspace, stderr io.Writer) ([]mir.Function, int) {
	p, err := workspacecompiler.Prepare(w)
	if err != nil {
		return nil, packageFailure(stderr, err)
	}
	r, err := p.Check()
	if err != nil {
		return nil, pipelineFailure(stderr, err)
	}
	if !r.Verified {
		return nil, checkLoadedWorkspace(w, "unlocked", workspaceCheckOptions{stable: true}, io.Discard, stderr)
	}
	return r.MIR.Functions, ExitSuccess
}
