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

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/genericplan"
	"github.com/0disoft/fairyc/internal/genericsource"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// Rebuild local source packages in isolation. No build scripts or user
// programs run during conversion. Preserve the original files before writing.
func migrateLanguage(ctx context.Context, path string, write bool, generation int, out, stderr io.Writer, report *migrationPlan, effects *effectMigration) int {
	temp, err := os.MkdirTemp("", "fairyc-migrate-")
	if err != nil {
		return packageFailure(stderr, err)
	}
	defer os.RemoveAll(temp)
	return migrateIn(ctx, path, temp, write, generation, out, stderr, report, nil, effects)
}

func migrateIn(ctx context.Context, path, temp string, write bool, generation int, out, stderr io.Writer, report *migrationPlan, chain *migrationStage, effects *effectMigration) int {
	root, err := os.OpenRoot(path)
	if err != nil {
		return packageFailure(stderr, err)
	}
	defer root.Close()
	var sourceInfo, targetInfo *migrationSnapshot
	if chain != nil {
		sourceInfo, targetInfo = &chain.Source, &chain.Target
	}
	original, err := workspaceloader.LoadContext(ctx, path)
	if err != nil {
		return pipelineFailure(stderr, err)
	}
	before, code := migrationProgram(original, stderr, sourceInfo, nil)
	if code != ExitSuccess {
		return code
	}
	edits, tests, err := stageLanguage(root, temp, original, before, generation, chain)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if report != nil {
		report.record(edits)
	}
	staged, err := workspaceloader.Load(temp)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if effects != nil {
		if err = effects.stage(staged, edits, &before); err != nil {
			return packageFailure(stderr, err)
		}
		staged, err = workspaceloader.LoadContext(ctx, temp)
		if err != nil {
			return packageFailure(stderr, err)
		}
	}
	var previewErr error
	var lock migrationEdit
	if report != nil {
		lock, previewErr = migrationLock(root, staged)
		if previewErr == nil {
			report.record([]migrationEdit{lock})
		} else {
			fmt.Fprintln(stderr, previewErr)
		}
	}
	var review *migrationReview
	if chain != nil {
		review = chain.Review
	}
	after, code := migrationProgram(staged, stderr, targetInfo, review)
	if code != ExitSuccess {
		if generation == 3 {
			fmt.Fprintln(stderr, "fairyc: review language 24 execution effects in a separate copy. No files changed.")
		} else if generation == 2 {
			fmt.Fprintln(stderr, "fairyc: review the reported language 23 boundaries in a separate copy, correct ownership and cleanup contracts, then rerun fairyc check. No files changed.")
		}
		return code
	}
	diffs := migrationDifferences(original, staged, before, after)
	if report != nil {
		report.Differences = diffs
		report.Status = "equal"
	}
	if len(diffs) > 0 {
		if report != nil {
			report.Status = "different"
		}
		return packageFailure(stderr, fmt.Errorf("migration changed a verified signature, effect, foreign contract or cleanup path. Review differences with --check --json before editing a separate copy"))
	}
	if tests {
		if code := runStableTest(ctx, []string{"--list"}, temp, strings.NewReader(""), io.Discard, stderr); code != ExitSuccess {
			return code
		}
	}
	backup, version := ".fairyc-v1-backup", "22"
	if generation >= 2 {
		backup, version = ".fairyc-v2-backup", "23"
		if generation == 3 {
			backup, version = ".fairyc-v3-backup", "24"
		}
		if _, err := root.Lstat(backup); err == nil {
			return packageFailure(stderr, fmt.Errorf("%s already exists: review the previous migration and move its backup outside the workspace before retrying", backup))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return packageFailure(stderr, err)
		}
	}
	if report != nil {
		if previewErr != nil {
			return packageFailure(stderr, nil)
		}
		if chain != nil {
			if err := os.WriteFile(filepath.Join(temp, lockfile.FileName), lock.After, 0600); err != nil {
				return packageFailure(stderr, err)
			}
		}
		report.Ready = true
		return ExitFormattingDifference
	}
	lock, err = migrationLock(root, staged)
	if err != nil {
		return packageFailure(stderr, err)
	}
	edits = append(edits, lock)
	if effects != nil {
		if code := effects.confirm(edits, write, out, stderr); !write || code != ExitSuccess {
			return code
		}
	}
	for _, edit := range edits {
		if generation >= 2 && bytes.Equal(edit.Before, edit.After) {
			continue
		}
		if _, err := fmt.Fprintln(out, "update", edit.Path); err != nil {
			return migrationReportFailure(stderr, "no files changed", err)
		}
	}
	if !write {
		return ExitFormattingDifference
	}
	if err := publishLanguage(ctx, root, edits, backup); err != nil {
		return packageFailure(stderr, err)
	}
	if _, err := fmt.Fprintln(out, "converted to language "+version+", originals in "+backup+"; run fairyc prepare --all"); err != nil {
		return migrationReportFailure(stderr, "migration applied, backup retained at "+backup, err)
	}
	return ExitSuccess
}

func stageLanguage(root *os.Root, temp string, w workspaceloader.Workspace, program mir.Program, generation int, chain *migrationStage) ([]migrationEdit, bool, error) {
	moves := map[string]map[int]int{}
	for _, fn := range program.Functions {
		for _, block := range fn.Blocks {
			for _, op := range block.Operations {
				if op.Kind != mir.OperationMove {
					continue
				}
				path, _ := w.DiagnosticLocalSource(op.Span)
				if path == "" {
					continue
				}
				if moves[path] == nil {
					moves[path] = map[int]int{}
				}
				moves[path][op.Span.StartByte] = op.Span.EndByte
			}
		}
	}
	var edits []migrationEdit
	tests := false
	total := 0
	for _, pkg := range w.Packages {
		if pkg.SourceKind == workspaceloader.SourceKindSDK {
			continue
		}
		if pkg.SourceKind != workspaceloader.SourceKindLocal || !filepath.IsLocal(pkg.Path) {
			return nil, false, fmt.Errorf("expected only local workspace members")
		}
		manifestPath := filepath.Join(pkg.Path, projectmanifest.FileName)
		manifest, err := migrationRead(root, manifestPath, projectmanifest.MaxBytes)
		if err != nil {
			return nil, false, err
		}
		old, err := projectmanifest.Parse(manifest)
		if err != nil {
			return nil, false, err
		}
		from, to := sdkstdlib.LanguageRevision, source.LanguageV2
		if generation >= 2 {
			from, to = source.LanguageV2, source.LanguageV3
			if generation == 3 {
				from, to = source.LanguageV3, source.LanguageV4
			}
		}
		if old.Package.Language != from || old.Package.Source != "src" || bytes.Count(manifest, []byte(from)) != 1 {
			return nil, false, fmt.Errorf("expected %s packages with src/", from)
		}
		next := bytes.Replace(manifest, []byte(from), []byte(to), 1)
		edits = append(edits, migrationEdit{manifestPath, manifest, next})
		for _, dir := range []string{"src", "tests"} {
			err := fs.WalkDir(root.FS(), filepath.ToSlash(filepath.Join(pkg.Path, dir)), func(name string, entry fs.DirEntry, err error) error {
				if err != nil {
					if dir == "tests" && name == filepath.ToSlash(filepath.Join(pkg.Path, dir)) && errors.Is(err, fs.ErrNotExist) {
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
				name = filepath.FromSlash(name)
				data, err := migrationRead(root, name, int64(source.DefaultLimits().MaxBytes))
				if err != nil {
					return err
				}
				total += len(data)
				if total > 32<<20 || len(edits) > 4096 {
					return fmt.Errorf("migration input exceeds package budget")
				}
				relative, err := filepath.Rel(pkg.Path, name)
				if err != nil {
					return err
				}
				relative = strings.TrimPrefix(filepath.ToSlash(relative), "src/")
				converted := data
				if generation == 1 {
					var lines *[]int
					if chain != nil {
						lines = new([]int)
					}
					converted, err = frontend.MigrateV2Mapped(source.NewFile(relative, data), moves[filepath.Join(w.Root, name)], lines)
					if lines != nil && *lines != nil {
						chain.Lines[filepath.ToSlash(name)] = *lines
					}
					if err != nil {
						return fmt.Errorf("%s: %w", name, err)
					}
				}
				tests = tests || dir == "tests"
				edits = append(edits, migrationEdit{name, data, converted})
				return nil
			})
			if err != nil {
				return nil, false, err
			}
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
	return publishLanguage(ctx, root, edits, ".fairyc-v1-backup")
}
func publishLanguage(ctx context.Context, root *os.Root, edits []migrationEdit, backup string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := root.Mkdir(backup, 0700); err != nil {
		return err
	}
	// Only this invocation's incomplete backup can be discarded. Once
	// publication begins, keep all originals even if rollback succeeds.
	discardPartial := func(cause error) error {
		return errors.Join(cause, root.RemoveAll(backup))
	}
	for _, e := range edits {
		if err := ctx.Err(); err != nil {
			return discardPartial(err)
		}
		if e.Before == nil {
			continue
		}
		name := filepath.Join(backup, e.Path)
		if err := root.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return discardPartial(err)
		}
		if err := writeMigrationFile(root, name, bytes.NewReader(e.Before), root.Link); err != nil {
			return discardPartial(err)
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
			if i == 0 && err != nil {
				return discardPartial(err)
			}
		}
		if err == nil && bytes.Equal(e.Before, e.After) {
			continue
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
			err = errors.Join(err, rollbackV2Edit(root, edits[j]))
		}
		return fmt.Errorf("originals retained in %s: %w. Compare the backup with current files before retrying", backup, err)
	}
	return nil
}

func rollbackV2Edit(root *os.Root, edit migrationEdit) error {
	// A write can fail on either side of publication. Leave an unchanged
	// original alone and never replace a concurrent edit.
	data, err := migrationRead(root, edit.Path, int64(max(len(edit.Before), len(edit.After))))
	switch {
	case edit.Before == nil && errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("rollback %s: %w", edit.Path, err)
	case edit.Before != nil && bytes.Equal(data, edit.Before):
		return nil
	case !bytes.Equal(data, edit.After):
		return fmt.Errorf("rollback conflict at %s: file changed", edit.Path)
	}
	if err := replaceMigrationFile(root, edit.Path, edit.Before); err != nil {
		return fmt.Errorf("rollback %s: %w", edit.Path, err)
	}
	return nil
}

func migrationProgram(w workspaceloader.Workspace, stderr io.Writer, snapshot *migrationSnapshot, review *migrationReview) (mir.Program, int) {
	if snapshot != nil {
		snapshot.SDK = w.SDKVersion()
	}
	p, err := workspacecompiler.Prepare(w)
	if err != nil {
		return mir.Program{}, packageFailure(stderr, err)
	}
	r, err := p.Check()
	if err != nil {
		return mir.Program{}, pipelineFailure(stderr, err)
	}
	if !r.Verified {
		if review != nil {
			review.capture(w, r.Execution)
		}
		return mir.Program{}, checkLoadedWorkspace(w, "unlocked", workspaceCheckOptions{stable: true}, io.Discard, stderr)
	}
	if snapshot != nil {
		snapshot.Interfaces = map[string]string{}
		snapshot.Generics = map[string]string{}
		for _, entry := range r.GenericProvenance.PackageInterfaces() {
			snapshot.Interfaces[entry.Coordinate.String()] = entry.Ordinary.String()
			snapshot.Generics[entry.Coordinate.String()] = entry.Generic.String()
		}
	}
	// Generated names contain the source digest, which changes with spelling.
	// Compare instantiated declarations by module, template and concrete bindings.
	decls := map[genericplan.DeclarationID]compiler.GenericDeclaration{}
	for _, d := range r.GenericProvenance.Declarations() {
		decls[d.ID] = d
	}
	names := map[string]string{}
	resources := map[string]string{}
	for _, origin := range r.GenericProvenance.Specializations() {
		if d, ok := decls[origin.Declaration]; ok {
			names[origin.GeneratedName] = fmt.Sprintf("%s%v", d.Name, origin.Bindings)
			if d.Kind == genericsource.OriginResource {
				resources[origin.GeneratedName] = migrationResourceName(d.Module, d.Name, origin.Bindings)
			}
		}
	}
	for i := range r.MIR.Functions {
		f := &r.MIR.Functions[i]
		f.DropGlueFor = migrationType(f.DropGlueFor, resources)
		f.ResultType = migrationType(f.ResultType, resources)
		for j, t := range f.ParameterTypes {
			f.ParameterTypes[j] = migrationType(t, resources)
		}
		for j, r := range f.Resources {
			f.Resources[j].Type = migrationType(r.Type, resources)
		}
		if pos := strings.LastIndex(f.Name, "::"); pos >= 0 {
			local := f.Name[pos+2:]
			if canonical, ok := resources[strings.TrimPrefix(local, "$drop$")]; ok && strings.HasPrefix(local, "$drop$") {
				f.Name = f.Name[:pos+2] + "$drop$" + canonical
			} else if canonical, ok := names[local]; ok {
				f.Name = f.Name[:pos+2] + canonical
			}
		}
	}
	slices.SortFunc(r.MIR.Functions, func(x, y mir.Function) int { return strings.Compare(x.Name, y.Name) })
	return r.MIR, ExitSuccess
}

func migrationLock(root *os.Root, staged workspaceloader.Workspace) (migrationEdit, error) {
	doc, err := lockfile.FromWorkspace(staged)
	if err != nil {
		return migrationEdit{}, err
	}
	next, err := lockfile.Marshal(doc)
	if err != nil {
		return migrationEdit{}, err
	}
	old, err := migrationRead(root, lockfile.FileName, lockfile.MaxBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return migrationEdit{}, err
	}
	return migrationEdit{lockfile.FileName, old, next}, nil
}
