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
	"github.com/0disoft/fairyc/internal/genericplan"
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
func migrateLanguage(ctx context.Context, path string, write, v3 bool, out, stderr io.Writer) int {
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
	before, code := migrationProgram(original, stderr)
	if code != ExitSuccess {
		return code
	}
	edits, tests, err := stageLanguage(root, temp, original, before, v3)
	if err != nil {
		return packageFailure(stderr, err)
	}
	staged, err := workspaceloader.Load(temp)
	if err != nil {
		return packageFailure(stderr, err)
	}
	after, code := migrationProgram(staged, stderr)
	if code != ExitSuccess {
		return code
	}
	if !sameMigrationContract(before, after) {

		return packageFailure(stderr, fmt.Errorf("migration changed a verified signature, effect, foreign contract or cleanup path"))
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
		if v3 && bytes.Equal(edit.Before, edit.After) {
			continue
		}
		if _, err := fmt.Fprintln(out, "update", edit.Path); err != nil {
			return migrationReportFailure(stderr, "no files changed", err)
		}
	}
	if !write {
		return ExitFormattingDifference
	}
	backup, version := ".fairyc-v1-backup", "22"
	if v3 {
		backup, version = ".fairyc-v2-backup", "23"
	}
	if err := publishLanguage(ctx, root, edits, backup); err != nil {
		return packageFailure(stderr, err)
	}
	if _, err := fmt.Fprintln(out, "converted to language "+version+", originals in "+backup+"; run fairyc prepare --all"); err != nil {
		return migrationReportFailure(stderr, "migration applied, backup retained at "+backup, err)
	}
	return ExitSuccess
}

func stageLanguage(root *os.Root, temp string, w workspaceloader.Workspace, program mir.Program, v3 bool) ([]migrationEdit, bool, error) {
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
		if v3 {
			from, to = source.LanguageV2, source.LanguageV3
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
				if !v3 {
					converted, err = frontend.MigrateV2WithMoves(source.NewFile(relative, data), moves[filepath.Join(w.Root, name)])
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
		return fmt.Errorf("originals retained in %s: %w", backup, err)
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

func migrationProgram(w workspaceloader.Workspace, stderr io.Writer) (mir.Program, int) {
	p, err := workspacecompiler.Prepare(w)
	if err != nil {
		return mir.Program{}, packageFailure(stderr, err)
	}
	r, err := p.Check()
	if err != nil {
		return mir.Program{}, pipelineFailure(stderr, err)
	}
	if !r.Verified {
		return mir.Program{}, checkLoadedWorkspace(w, "unlocked", workspaceCheckOptions{stable: true}, io.Discard, stderr)
	}
	// Generated names contain the source digest, which changes with spelling.
	// Compare instantiated declarations by module, template and concrete bindings.
	decls := map[genericplan.DeclarationID]string{}
	for _, d := range r.GenericProvenance.Declarations() {
		decls[d.ID] = d.Name
	}
	names := map[string]string{}
	for _, origin := range r.GenericProvenance.Specializations() {
		if name, ok := decls[origin.Declaration]; ok {
			names[origin.GeneratedName] = fmt.Sprintf("%s%v", name, origin.Bindings)
		}
	}
	for i := range r.MIR.Functions {
		f := &r.MIR.Functions[i]
		if pos := strings.LastIndex(f.Name, "::"); pos >= 0 {
			if canonical, ok := names[f.Name[pos+2:]]; ok {
				f.Name = f.Name[:pos+2] + canonical
			}
		}
	}
	slices.SortFunc(r.MIR.Functions, func(x, y mir.Function) int { return strings.Compare(x.Name, y.Name) })
	return r.MIR, ExitSuccess
}

func sameMigrationContract(a, b mir.Program) bool {
	if !slices.EqualFunc(a.ForeignFunctions, b.ForeignFunctions, func(x, y mir.ForeignFunction) bool {
		return x.Name == y.Name && x.LinkName == y.LinkName && mir.CompatibleForeignSignature(x, y)
	}) {
		return false
	}
	return slices.EqualFunc(a.Functions, b.Functions, func(x, y mir.Function) bool {
		if x.Name != y.Name || x.ResultType != y.ResultType || !slices.Equal(x.ParameterTypes, y.ParameterTypes) || !slices.Equal(x.Effects, y.Effects) || x.DropGlueFor != y.DropGlueFor {
			return false
		}
		actions := func(u, v []mir.CleanupAction) bool {
			return slices.EqualFunc(u, v, func(i, j mir.CleanupAction) bool {
				if i.Kind != j.Kind {
					return false
				}
				for k, r := range x.Resources {
					if i.Binding == r.Binding {
						return k < len(y.Resources) && y.Resources[k].Type == r.Type && y.Resources[k].Binding == j.Binding
					}
				}
				return true
			})
		}
		if !slices.EqualFunc(x.CleanupPaths, y.CleanupPaths, func(i, j mir.CleanupPathFact) bool { return i.ExitKind == j.ExitKind && actions(i.Actions, j.Actions) }) {
			return false
		}
		return slices.EqualFunc(x.ResultBranches, y.ResultBranches, func(i, j mir.ResultBranchFact) bool {
			return i.EvaluationCount == j.EvaluationCount && i.SuccessPayload == j.SuccessPayload && i.ErrorPayload == j.ErrorPayload && slices.Equal(i.ResultTemporaryDeadOn, j.ResultTemporaryDeadOn) && actions(i.ErrorCleanupActions, j.ErrorCleanupActions)
		})
	})
}
