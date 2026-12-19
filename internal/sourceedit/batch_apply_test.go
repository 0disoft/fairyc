package sourceedit

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestApplyBatchRestoresEarlierFilesOnPublicationFailure(t *testing.T) {
	for _, test := range []struct {
		name                  string
		cancel                bool
		failRollback          bool
		modifyPublishedSource bool
	}{
		{name: "restore"},
		{name: "preserve recovery", failRollback: true},
		{name: "cancel after first publication", cancel: true},
		{name: "preserve intervening edit", modifyPublishedSource: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			first := editApplyFixture(t)
			const second = "module other;fn i32 helper(){return 2;}\n"
			editFile(t, first.root, "src/other.fy", second)
			workspace, err := workspaceloader.Load(first.root)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := PlanBodies(workspace, []BodyEdit{
				{Module: "main", Function: "helper", Expected: Digest(first.before), Body: []byte("{return 1;}")},
				{Module: "other", Function: "helper", Expected: Digest([]byte(second)), Body: []byte("{return 3;}")},
			})
			if err != nil {
				t.Fatal(err)
			}
			publishFailure := errors.New("injected publish failure")
			rollbackFailure := errors.New("injected rollback failure")
			interveningEdit := strings.Replace(string(first.after), "return 1", "return 9", 1)
			if interveningEdit == string(first.after) {
				t.Fatal("fixture must change the published source without changing its size")
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			wantErr, wantCalls := error(publishFailure), 3
			if test.cancel {
				wantErr, wantCalls = context.Canceled, 2
			}
			if test.modifyPublishedSource {
				wantCalls = 2
			}
			calls := 0
			err = plan.ApplyWithOptions(ApplyOptions{Context: ctx, Rename: func(root *os.Root, from, to string) error {
				calls++
				if calls == 2 && !test.cancel {
					if test.modifyPublishedSource {
						if err := root.WriteFile(filepath.FromSlash(first.path), []byte(interveningEdit), 0o600); err != nil {
							t.Fatal(err)
						}
					}
					return publishFailure
				}
				if test.failRollback && calls == 3 {
					return rollbackFailure
				}
				err := root.Rename(from, to)
				if err == nil && test.cancel && calls == 1 {
					cancel()
				}
				return err
			}})
			if !errors.Is(err, wantErr) || errors.Is(err, rollbackFailure) != test.failRollback ||
				errors.Is(err, durablefile.ErrIdentityChanged) != test.modifyPublishedSource || calls != wantCalls ||
				plan.Report.Edits[0].Applied || plan.Report.Edits[1].Applied {
				t.Fatalf("publication failure = %v, renames = %d", err, calls)
			}
			wantMain := first.before
			lock := filepath.Join(first.root, editLock)
			if test.modifyPublishedSource {
				wantMain = []byte(interveningEdit)
			} else if test.failRollback {
				wantMain = first.after
			}
			if test.failRollback || test.modifyPublishedSource {
				checkBatchRecoveryJournal(t, first.root, err, map[string]batchRecoveryContents{
					"src/main.fy":  {string(first.before), string(first.after)},
					"src/other.fy": {second, strings.Replace(second, "return 2", "return 3", 1)},
				})
				stages, err := filepath.Glob(filepath.Join(first.root, "src", ".tmp-*"))
				if err != nil || len(stages) != 2 {
					t.Fatalf("original staging files missing: %v %v", stages, err)
				}
			} else {
				if _, err := os.Lstat(lock); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("restored batch left lock: %v", err)
				}
				stages, err := filepath.Glob(filepath.Join(first.root, "src", ".tmp-*"))
				if err != nil || len(stages) != 0 {
					t.Fatalf("restored batch left staging files: %v %v", stages, err)
				}
			}
			for path, want := range map[string]string{"src/main.fy": string(wantMain), "src/other.fy": second, "fairy.lock": "retain lock bytes\n"} {
				got, err := os.ReadFile(filepath.Join(first.root, filepath.FromSlash(path)))
				if err != nil || string(got) != want {
					t.Fatalf("%s = %q, expected %q (%v)", path, got, want, err)
				}
			}
		})
	}
}

type batchRecoveryContents struct {
	before, after string
}

func checkBatchRecoveryJournal(t *testing.T, root string, applyErr error, want map[string]batchRecoveryContents) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, editLock))
	if err != nil || len(entries) != 1 {
		t.Fatalf("recovery journal missing: %v %v", entries, err)
	}
	journalPath := filepath.Join(editLock, entries[0].Name())
	if !strings.Contains(applyErr.Error(), "batch recovery required; inspect "+filepath.ToSlash(journalPath)+":") {
		t.Fatalf("error does not identify recovery journal %q: %v", journalPath, applyErr)
	}
	data, err := os.ReadFile(filepath.Join(root, journalPath))
	if err != nil {
		t.Fatal(err)
	}
	var journal struct {
		Schema string `json:"schema"`
		Files  []struct {
			Path   string `json:"path"`
			Backup string `json:"backup"`
			Before string `json:"beforeSha256"`
			After  string `json:"afterSha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &journal); err != nil || journal.Schema != "fairyc.edit-batch-recovery/v1" || len(journal.Files) != len(want) {
		t.Fatalf("invalid recovery journal: %s (%v)", data, err)
	}
	for _, file := range journal.Files {
		expected, ok := want[file.Path]
		if !ok || file.Before != Digest([]byte(expected.before)) || file.After != Digest([]byte(expected.after)) {
			t.Fatalf("invalid recovery record: %+v", file)
		}
		delete(want, file.Path)
		backup := filepath.FromSlash(file.Backup)
		if filepath.Dir(backup) != filepath.Dir(filepath.FromSlash(file.Path)) || !strings.HasPrefix(filepath.Base(backup), ".tmp-") {
			t.Fatalf("invalid backup path for %s: %q", file.Path, file.Backup)
		}
		got, err := os.ReadFile(filepath.Join(root, backup))
		if err != nil || string(got) != expected.before {
			t.Fatalf("unusable backup for %s: %q (%v)", file.Path, got, err)
		}
	}
}

const otherBatchSource = "module other;fn i32 helper(){return 2;}\n"

func twoFileBatch(t *testing.T) (BatchPlan, Plan) {
	t.Helper()
	first := editApplyFixture(t)
	editFile(t, first.root, "src/other.fy", otherBatchSource)
	workspace, err := workspaceloader.Load(first.root)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanBodies(workspace, []BodyEdit{
		{Module: "main", Function: "helper", Expected: Digest(first.before), Body: []byte("{return 1;}")},
		{Module: "other", Function: "helper", Expected: Digest([]byte(otherBatchSource)), Body: []byte("{return 3;}")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return plan, first
}

func assertBatchState(t *testing.T, plan BatchPlan, first Plan, applied bool) {
	t.Helper()
	if len(plan.Report.Edits) != 2 || plan.Report.Edits[0].Applied != applied || plan.Report.Edits[1].Applied != applied {
		t.Fatalf("expected applied=%t for both edits: %+v", applied, plan.Report)
	}
	main, other := first.before, otherBatchSource
	if applied {
		main, other = first.after, strings.Replace(other, "return 2", "return 3", 1)
	}
	assertEditFile(t, first.root, first.path, main)
	assertEditFile(t, first.root, "src/other.fy", []byte(other))
	assertEditFile(t, first.root, "fairy.lock", []byte("retain lock bytes\n"))
	if entries, err := os.ReadDir(filepath.Join(first.root, "src")); err != nil || len(entries) != 2 {
		t.Fatalf("unexpected staging files: %v, %v", entries, err)
	}
	if _, err := os.Lstat(filepath.Join(first.root, editLock)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("edit lock remained: %v", err)
	}
}

func TestApplyBatchJournalWriteFailureCanRetry(t *testing.T) {
	plan, first := twoFileBatch(t)
	failure := errors.New("journal write interrupted")
	renames := 0
	err := plan.ApplyWithOptions(ApplyOptions{
		Write: func(f *os.File, data []byte) (int, error) {
			if filepath.Base(filepath.Dir(f.Name())) != editLock {
				return f.Write(data)
			}
			n, err := f.Write(data[:len(data)/2])
			return n, errors.Join(err, failure)
		},
		Rename: func(root *os.Root, from, to string) error {
			renames++
			return root.Rename(from, to)
		},
	})
	if !errors.Is(err, failure) || renames != 0 {
		t.Fatalf("partial journal: %v, renames=%d", err, renames)
	}
	assertBatchState(t, plan, first, false)
	if err := plan.ApplyWithOptions(); err != nil {
		t.Fatalf("retry: %v", err)
	}
	assertBatchState(t, plan, first, true)
}

func TestApplyBatchCleanupFailureDoesNotAllowReplay(t *testing.T) {
	plan, first := twoFileBatch(t)
	const blocker = editLock + "/hold"
	err := plan.ApplyWithOptions(ApplyOptions{
		Rename: func(root *os.Root, from, to string) error {
			if err := root.WriteFile(blocker, []byte("hold"), 0600); err != nil {
				return err
			}
			return root.Rename(from, to)
		},
	})
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || !strings.Contains(err.Error(), "edit batch published before cleanup failed") {
		t.Fatalf("expected post-publication cleanup error, got %v", err)
	}
	assertEditFile(t, first.root, blocker, []byte("hold"))
	// Remove the obstruction and lock so neither can mask a replayable plan.
	if err := os.Remove(filepath.Join(first.root, blocker)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(first.root, editLock)); err != nil {
		t.Fatalf("unexpected recovery files after publication: %v", err)
	}
	assertBatchState(t, plan, first, true)
	if err := plan.ApplyWithOptions(); err == nil || !strings.Contains(err.Error(), "already applied edit batch") {
		t.Fatalf("expected consumed batch to reject replay, got %v", err)
	}
	assertBatchState(t, plan, first, true)
}
