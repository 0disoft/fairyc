package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const migrationBackup = ".fairyc-migration-v1.json"

type migrationEdit struct {
	Path          string
	Before, After []byte
}

func migrationRead(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := durablefile.OpenRegular(root, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("oversized migration input %s", name)
	}
	return data, err
}

func planMigration(root *os.Root, w workspaceloader.Workspace) ([]migrationEdit, error) {
	var edits []migrationEdit
	for _, p := range w.Packages {
		if p.SourceKind != workspaceloader.SourceKindLocal {
			continue
		}
		name := filepath.Join(p.Path, projectmanifest.FileName)
		data, err := migrationRead(root, name, projectmanifest.MaxBytes)
		if err != nil {
			return nil, err
		}
		if sha256.Sum256(data) != p.ManifestDigest {
			return nil, fmt.Errorf("manifest changed while planning %s", name)
		}
		before, err := projectmanifest.Parse(data)
		if err != nil {
			return nil, err
		}
		if before.Package.Language == sdkstdlib.LanguageRevision {
			continue
		}
		if bytes.Count(data, []byte("fairyc-language/20")) != 1 {
			return nil, fmt.Errorf("ambiguous language in %s, update manually", name)
		}
		next := bytes.Replace(data, []byte("fairyc-language/20"), []byte(sdkstdlib.LanguageRevision), 1)
		after, err := projectmanifest.Parse(next)
		if err != nil || after.Package.Language != sdkstdlib.LanguageRevision {
			return nil, fmt.Errorf("cannot rewrite %s safely", name)
		}
		edits = append(edits, migrationEdit{name, data, next})
	}
	doc, err := lockfile.FromWorkspace(w)
	if err != nil {
		return nil, err
	}
	old, err := migrationRead(root, lockfile.FileName, lockfile.MaxBytes)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if previous, e := lockfile.Parse(old); e == nil && lockfile.MatchesWorkspace(previous, w) == nil {
		return edits, nil
	}
	data, err := lockfile.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return append(edits, migrationEdit{lockfile.FileName, old, data}), nil
}

func replaceMigrationFile(root *os.Root, name string, data []byte) error {
	if data == nil {
		return root.Remove(name)
	}
	return writeMigrationFile(root, name, bytes.NewReader(data), root.Rename)
}

func writeMigrationFile(root *os.Root, name string, src io.Reader, publish func(string, string) error) error {
	f, tmp, err := durablefile.CreateTemporary(root, filepath.Dir(name))
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	if _, err = io.Copy(f, src); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = publish(tmp, name); err != nil {
		return err
	}
	return durablefile.SyncDirectory(root, filepath.Dir(name))
}

func publishMigration(root *os.Root, edits []migrationEdit, rollback bool) error {
	// Preflight all paths before touching the first one, including recovery
	// from an interruption between individual renames.
	for _, e := range edits {
		if !filepath.IsLocal(e.Path) || filepath.Clean(e.Path) != e.Path || e.Path != lockfile.FileName && filepath.Base(e.Path) != projectmanifest.FileName {
			return fmt.Errorf("invalid migration path")
		}
		if e.Path != lockfile.FileName {
			if _, err := projectmanifest.Parse(e.Before); err != nil || !bytes.Equal(e.After, bytes.Replace(e.Before, []byte("fairyc-language/20"), []byte(sdkstdlib.LanguageRevision), 1)) {
				return fmt.Errorf("invalid manifest backup")
			}
		} else if _, err := lockfile.Parse(e.After); err != nil {
			return err
		}
		current, err := migrationRead(root, e.Path, lockfile.MaxBytes)
		if err != nil && !(errors.Is(err, os.ErrNotExist) && e.Before == nil) {
			return err
		}
		if rollback && e.Path == lockfile.FileName {
			// A subsequent explicit native lock may add host profiles to this graph.
			if doc, err := lockfile.Parse(current); err == nil {
				doc.Native = nil
				if data, err := lockfile.Marshal(doc); err == nil && bytes.Equal(data, e.After) {
					continue
				}
			}
		}
		// A missing original lock is distinct from a later interrupted write.
		matchesBefore := (e.Before == nil) == errors.Is(err, os.ErrNotExist) && bytes.Equal(current, e.Before)
		if !matchesBefore && !(rollback && bytes.Equal(current, e.After)) {
			return fmt.Errorf("migration conflict at %s", e.Path)
		}
	}
	for _, e := range edits {
		data := e.After
		if rollback {
			data = e.Before
		}
		if err := replaceMigrationFile(root, e.Path, data); err != nil && !(data == nil && errors.Is(err, os.ErrNotExist)) {
			return err
		}
	}
	return nil
}

func runMigrate(args []string, path string, out, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "--check" && args[0] != "--plan" && args[0] != "--apply" && args[0] != "--rollback" {
		return invocationError(stderr, "migrate requires --check, --plan, --apply or --rollback")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return packageFailure(stderr, err)
	}
	defer root.Close()
	if args[0] == "--rollback" {
		data, err := migrationRead(root, migrationBackup, 64<<20)
		if err != nil {
			return packageFailure(stderr, err)
		}
		var edits []migrationEdit
		if err = json.Unmarshal(data, &edits); err != nil {
			return packageFailure(stderr, err)
		}
		if err = publishMigration(root, edits, true); err != nil {
			return packageFailure(stderr, err)
		}
		if err = root.Remove(migrationBackup); err != nil {
			return packageFailure(stderr, err)
		}
		if _, err := fmt.Fprintln(out, "restored manifests and lock"); err != nil {
			return migrationReportFailure(stderr, "rollback completed", err)
		}
		return ExitSuccess
	}
	w, err := workspaceloader.LoadMigration(path)
	if err != nil {
		return packageFailure(stderr, err)
	}
	edits, err := planMigration(root, w)
	if err != nil {
		return packageFailure(stderr, err)
	}
	for _, e := range edits {
		if _, err := fmt.Fprintln(out, "update", e.Path); err != nil {
			return migrationReportFailure(stderr, "no files changed", err)
		}
	}
	if code := checkLoadedWorkspace(w, "unlocked", workspaceCheckOptions{stable: true, migration: true}, io.Discard, stderr); code != ExitSuccess {
		return code
	}
	if len(edits) == 0 {
		if _, err := fmt.Fprintln(out, "already current"); err != nil {
			return migrationReportFailure(stderr, "already current", err)
		}
		return ExitSuccess
	}
	if args[0] == "--check" {
		return ExitFormattingDifference
	}
	if args[0] == "--plan" {
		return ExitSuccess
	}
	data, err := json.Marshal(edits)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if len(data) > 64<<20 {
		return packageFailure(stderr, fmt.Errorf("migration backup too large"))
	}
	// Link only a complete, closed snapshot. A failed or interrupted write
	// must not occupy the exclusive backup name needed for the next attempt.
	if err = writeMigrationFile(root, migrationBackup, bytes.NewReader(data), root.Link); err != nil {
		return packageFailure(stderr, fmt.Errorf("publish migration backup: %w", err))
	}
	if err = publishMigration(root, edits, false); err != nil {
		return packageFailure(stderr, fmt.Errorf("%w (backup retained for migrate --rollback)", err))
	}
	if _, err := fmt.Fprintln(out, "applied, backup", migrationBackup); err != nil {
		return migrationReportFailure(stderr, "migration applied, backup retained at "+migrationBackup, err)
	}
	return ExitSuccess
}

func migrationReportFailure(stderr io.Writer, state string, cause error) int {
	_, _ = fmt.Fprintf(stderr, "fairyc: write output failed (%s): %s\n", state, safeDisplayText(cause.Error()))
	return ExitInternalFailure
}

func reportMigrationIssues(stderr io.Writer, w workspaceloader.Workspace, issues []semantic.Unsupported) int {
	for _, issue := range issues {
		at := issue.Span
		path, data, ok := w.DiagnosticSource(at.Package, at.Source)
		if !ok {
			if err := writeStableUnsupportedSemantics(stderr, []semantic.Unsupported{issue}); err != nil {
				return ExitInternalFailure
			}
			continue
		}
		positions := diagnosticPositionIndex{source: data}
		line, column := positions.position(at.StartByte)
		if _, err := fmt.Fprintf(stderr, "%s:%d:%d: manual migration required: %s [bytes %d..%d]\n", safeDisplayText(path), line, column, safeDisplayText(issue.Feature), at.StartByte, at.EndByte); err != nil {
			return ExitInternalFailure
		}
	}
	return ExitSourceDiagnostics
}
