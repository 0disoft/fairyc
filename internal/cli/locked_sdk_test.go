package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func retainedFileSearchLock(t *testing.T) []byte {
	t.Helper()
	return fileSearchLock(t, "stage0.87")
}

func fileSearchLock(t *testing.T, stage string) []byte {
	t.Helper()
	lock, err := os.ReadFile(filepath.Join("testdata", "compatibility", stage+"-file-search.lock"))
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

func TestLockedSDKSurvivesTestOnlyVectorImport(t *testing.T) {
	for _, stage := range []string{"stage0.87", "stage0.90"} {
		t.Run(stage, func(t *testing.T) {
			testLockedSDKTestOnlyVectorImport(t, stage)
		})
	}
}

func testLockedSDKTestOnlyVectorImport(t *testing.T, stage string) {
	t.Helper()
	root := copyLockedFileSearch(t, preview6FileSearch(), fileSearchLock(t, stage))
	writeTestSource(t, root, "tests/vector.fy", "module tests::vector; import std::vec as vec;")
	workspace, _, err := loadWorkspaceWithLock(root, true)
	if err != nil {
		t.Fatal(err)
	}
	tests, err := workspaceloader.WithRootTests(workspace)
	if err != nil {
		t.Fatal(err)
	}
	sdk, found := tests.Package(sdkstdlib.PackagePath)
	if !found || sdk.Manifest.Package.Version != "0.0.0-"+stage {
		t.Fatalf("test overlay selected SDK %q", sdk.Manifest.Package.Version)
	}
	owners, err := tests.SDKStorageOwners()
	if err != nil || len(owners) != 1 {
		t.Fatalf("test overlay lost retained vector authority: %v %v", owners, err)
	}
}

func TestUnlockedWorkspaceRefreshesSDKVersionWithSameSources(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, preview6FileSearch()); err != nil {
		t.Fatal(err)
	}
	oldLock := fileSearchLock(t, "stage0.90")
	oldDocument, err := lockfile.Parse(oldLock)
	if err != nil {
		t.Fatal(err)
	}
	writeTestSource(t, root, lockfile.FileName, string(oldLock))
	code, stdout, stderr := runForTest([]string{"check"}, root)
	if code != ExitSuccess || !strings.HasSuffix(stdout, "lock updated\n") || stderr != "" {
		t.Fatalf("unlocked check: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	newDocument, _, err := lockfile.Read(filepath.Join(root, lockfile.FileName))
	if err != nil {
		t.Fatal(err)
	}
	findSDK := func(doc lockfile.Document) lockfile.PackageRecord {
		t.Helper()
		for _, record := range doc.Packages {
			if record.Role == packagegraph.RoleStandardLibrary {
				return record
			}
		}
		t.Fatal("lock has no SDK record")
		return lockfile.PackageRecord{}
	}
	oldSDK, newSDK := findSDK(oldDocument), findSDK(newDocument)
	if oldSDK.Version != "0.0.0-stage0.90" || newSDK.Version != "0.1.0" || newSDK.ID == oldSDK.ID ||
		newSDK.SourceDigest != oldSDK.SourceDigest || newSDK.SourceIdentity != oldSDK.SourceIdentity {
		t.Fatalf("SDK version migration changed the source or reused the instance ID: old=%+v new=%+v", oldSDK, newSDK)
	}
	code, stdout, stderr = runForTest([]string{"check", "--locked"}, root)
	if code != ExitSuccess || !strings.HasSuffix(stdout, "lock verified\n") || stderr != "" {
		t.Fatalf("locked check after migration: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestUnlockedWorkspaceRefreshesRetainedSDK(t *testing.T) {
	fixture := preview6FileSearch()
	root := t.TempDir()
	if err := os.CopyFS(root, fixture); err != nil {
		t.Fatal(err)
	}
	retained := retainedFileSearchLock(t)
	writeTestSource(t, root, lockfile.FileName, string(retained))
	code, stdout, stderr := runForTest([]string{"check"}, root)
	if code != ExitSuccess || !strings.HasSuffix(stdout, "lock updated\n") || stderr != "" {
		t.Fatalf("unlocked check: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	document, lock, err := lockfile.Read(filepath.Join(root, lockfile.FileName))
	if err != nil {
		t.Fatal(err)
	}
	pin, err := document.SDKPin()
	if err != nil {
		t.Fatal(err)
	}
	if pin == nil || pin.Version != sdkstdlib.Version || bytes.Equal(lock, retained) {
		t.Fatalf("unlocked check did not refresh to the default SDK: %+v", pin)
	}
}

func TestLockedSDKRejectsUnavailableSource(t *testing.T) {
	current, err := sdkstdlib.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		version   string
		digest    string
		wantError string
	}{
		{name: "unbundled version", version: "0.0.0-stage0.86", wantError: "is not bundled"},
		{name: "wrong source digest", digest: current.Digest.String(), wantError: "source digest does not match"},
	} {
		t.Run(test.name, func(t *testing.T) {
			document, err := lockfile.Parse(retainedFileSearchLock(t))
			if err != nil {
				t.Fatal(err)
			}
			index := slices.IndexFunc(document.Packages, func(record lockfile.PackageRecord) bool {
				return record.Role == packagegraph.RoleStandardLibrary
			})
			if index < 0 {
				t.Fatal("retained fixture has no SDK record")
			}
			record := &document.Packages[index]
			previousID := record.ID
			if test.version != "" {
				record.Version = test.version
			}
			if test.digest != "" {
				record.SourceDigest = test.digest
				record.SourceIdentity = strings.Join([]string{record.SDKIdentity, record.RuntimeABI, record.SourceDigest}, ";")
			}
			id, err := packagegraph.ComputeInstanceID(packagegraph.Identity{
				PackageUID: record.PackageUID, SourceIdentity: record.SourceIdentity,
				VersionIdentity: record.Version, Features: record.Features,
			})
			if err != nil {
				t.Fatal(err)
			}
			record.ID = id.String()
			for i := range document.Dependencies {
				if document.Dependencies[i].Target == previousID {
					document.Dependencies[i].Target = record.ID
				}
			}
			slices.SortFunc(document.Packages, func(a, b lockfile.PackageRecord) int { return strings.Compare(a.ID, b.ID) })
			lock, err := lockfile.Marshal(document)
			if err != nil {
				t.Fatalf("test lock must be structurally valid: %v", err)
			}
			root := copyLockedFileSearch(t, preview6FileSearch(), lock)
			code, stdout, stderr := runForTest([]string{"check", "--locked"}, root)
			if code != ExitPackageFailure || stdout != "" || !strings.Contains(stderr, test.wantError) {
				t.Fatalf("locked check: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}
