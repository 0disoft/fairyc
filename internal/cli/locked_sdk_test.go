package cli

import (
	"bytes"
	"encoding/json"
	"io/fs"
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
	for _, test := range []struct{ fixture, version string }{
		{"stage0.87", "0.0.0-stage0.87"},
		{"stage0.90", "0.0.0-stage0.90"},
		{"sdk-0.6.0", "0.6.0"},
		{"sdk-0.7.0", "0.7.0"},
		{"sdk-0.8.0", "0.8.0"},
	} {
		t.Run(test.fixture, func(t *testing.T) {
			testLockedSDKTestOnlyVectorImport(t, test.fixture, test.version)
		})
	}
}

func testLockedSDKTestOnlyVectorImport(t *testing.T, fixture, version string) {
	t.Helper()
	root := migratedWorkspace(t, preview6FileSearch(), fileSearchLock(t, fixture))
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
	if !found || sdk.Manifest.Package.Version != sdkstdlib.Version || sdk.Manifest.Package.Version == version {
		t.Fatalf("test overlay selected SDK %q", sdk.Manifest.Package.Version)
	}
	owners, err := tests.SDKStorageOwners()
	if err != nil || len(owners) != 1 {
		t.Fatalf("test overlay lost retained vector authority: %v %v", owners, err)
	}
}

func TestUnlockedWorkspaceRefreshesSDKVersionAndSources(t *testing.T) {
	vectorLock, err := os.ReadFile("testdata/compatibility/sdk-0.8.0-vector.lock")
	if err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []struct {
		name  string
		files fs.FS
		lock  []byte
	}{
		{"core", preview6FileSearch(), fileSearchLock(t, "sdk-0.8.0")},
		{"vector", os.DirFS("testdata/compatibility/stage0.90-vector"), vectorLock},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, fixture.files); err != nil {
				t.Fatal(err)
			}
			writeTestSource(t, root, lockfile.FileName, string(fixture.lock))
			testUnlockedSDKRefresh(t, root, fixture.lock)
		})
	}
}

func testUnlockedSDKRefresh(t *testing.T, root string, oldLock []byte) {
	t.Helper()
	var oldDocument lockfile.Document
	err := json.Unmarshal(oldLock, &oldDocument)
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runForTest([]string{"migrate", "--apply"}, root)
	if code != ExitSuccess || !strings.Contains(stdout, "applied") || stderr != "" {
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
	if oldSDK.Version != "0.8.0" || newSDK.Version != sdkstdlib.Version || newSDK.ID == oldSDK.ID {
		t.Fatalf("SDK migration must select the new version and instance ID: old=%+v new=%+v", oldSDK, newSDK)
	}
	if newSDK.SourceDigest == oldSDK.SourceDigest || newSDK.SourceIdentity == oldSDK.SourceIdentity {
		t.Fatalf("SDK migration must select the updated bundle bytes: old=%+v new=%+v", oldSDK, newSDK)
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
	code, stdout, stderr := runForTest([]string{"migrate", "--apply"}, root)
	if code != ExitSuccess || !strings.Contains(stdout, "applied") || stderr != "" {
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
	current, err := sdkstdlib.LoadVersion(sdkstdlib.PreviousVersion, false)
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
			root := migratedWorkspace(t, preview6FileSearch(), retainedFileSearchLock(t))
			document, _, err := lockfile.Read(filepath.Join(root, lockfile.FileName))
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
			if test.version != "" {
				if err := lockfile.Validate(document); err == nil {
					t.Fatal("admitted retired SDK")
				}
				return
			}
			lock, err := lockfile.Marshal(document)
			if err != nil {
				t.Fatalf("test lock must be structurally valid: %v", err)
			}
			original := readSourceFixture(t, root, lockfile.FileName)
			defer writeTestSource(t, root, lockfile.FileName, string(original))
			writeTestSource(t, root, lockfile.FileName, string(lock))
			code, stdout, stderr := runForTest([]string{"check", "--locked"}, root)
			if code != ExitPackageFailure || stdout != "" || !strings.Contains(stderr, test.wantError) {
				t.Fatalf("locked check: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}
