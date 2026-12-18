package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/packagesource"
)

func readSourceFixture(t *testing.T, root, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func packageFixtureArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for name, contents := range files {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestLockedSourceBundle(t *testing.T) {
	proveLockedSourceBundle(t, "")
}

func TestReleaseInstalledSourceBundle(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted compiler")
	}
	proveLockedSourceBundle(t, compiler)
}

func proveLockedSourceBundle(t *testing.T, compiler string) {
	t.Helper()
	root := remoteCLIWorkspace(t)
	run := func(root string, args ...string) publicCLIObservation {
		t.Helper()
		if compiler != "" {
			return observePublicCLI(t, root, compiler, args...)
		}
		code, stdout, stderr := runForTest(args, root)
		return publicCLIObservation{status: code, stdout: stdout, stderr: stderr}
	}
	requireOK := func(root string, args ...string) {
		t.Helper()
		if got := run(root, args...); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("%v: %+v", args, got)
		}
	}
	requireFailure := func(root string, status int, diagnostic string, args ...string) {
		t.Helper()
		if got := run(root, args...); got.status != status || got.stdout != "" || !strings.Contains(got.stderr, diagnostic) {
			t.Fatalf("%v: %+v", args, got)
		}
	}
	for _, args := range [][]string{{"source-bundle", "export", "outside.zip"}, {"source-bundle", "import", "../outside.zip"}, {"source-bundle", "import", "C:outside.zip"}} {
		requireFailure(root, ExitInvalidInvocation, "source-bundle", args...)
	}
	plan, err := packagesource.Parse(readSourceFixture(t, root, packagesource.FileName))
	if err != nil {
		t.Fatal(err)
	}
	// The second archive sorts after the first. A late failure must leave no cache publication.
	manifest := string(readSourceFixture(t, root, "fairy.toml"))
	manifest = strings.Replace(manifest, `members=["vendor/math"]`, `members=["vendor/math","vendor/offset"]`, 1)
	manifest += "\n[dependencies.offset]\npath=\"vendor/offset\"\nversion=\"1.0.0\"\nfeatures=[]\n"
	writeWorkspaceFile(t, root, "fairy.toml", manifest)
	offset := packageFixtureArchive(t, map[string]string{
		"fairy.toml":    "schema=\"fairyc.manifest/v1\"\n[package]\nuid=\"example.offset\"\nname=\"offset\"\nversion=\"1.0.0\"\nlanguage=\"fairyc-language/21\"\nsource=\"src\"\n",
		"src/offset.fy": "module offset;pub fn i32 value(){return 0;}\n",
	})
	digest := sha256.Sum256(offset)
	pin := packagesource.Pin{Path: "vendor/offset", PackageUID: "example.offset", Version: "1.0.0", URL: "https://packages.example/offset.zip", SHA256: hex.EncodeToString(digest[:])}
	plan.Packages = append(plan.Packages, pin)
	writeWorkspaceFile(t, root, packagesource.FileName, string(preparationJSON(t, plan)))
	writeWorkspaceFile(t, root, packagesource.CachePath+"/"+pin.SHA256+".zip", string(offset))

	requireOK(root, "experimental", "fetch-packages", "--offline")
	requireOK(root, "check")
	requireOK(root, "lock")
	requirePublicCLIObservation(t, run(root, "source-bundle", "export", "build/sources.zip"),
		publicCLIObservation{stdout: "source bundle exported: build/sources.zip (2 archive(s))\n"})
	good := readSourceFixture(t, root, "build/sources.zip")
	if compiler == "" {
		requireRetainedPublication(t, root, "build/retained.zip", "source-bundle", "export", "build/retained.zip")
		if !bytes.Equal(good, readSourceFixture(t, root, "build/retained.zip")) {
			t.Fatal("incomplete source bundle")
		}
	}
	requireFailure(root, ExitPackageFailure, "refusing to overwrite", "source-bundle", "export", "build/sources.zip")
	requireOK(root, "source-bundle", "export", "build/copy.zip")
	if !bytes.Equal(good, readSourceFixture(t, root, "build/copy.zip")) || !bytes.Equal(good, readSourceFixture(t, root, "build/sources.zip")) {
		t.Fatal("source bundle bytes are not stable")
	}

	target := t.TempDir()
	protected := map[string][]byte{}
	for _, name := range []string{"fairy.toml", packagesource.FileName, "fairy.lock", "src/main.fy"} {
		protected[name] = readSourceFixture(t, root, name)
		writeWorkspaceFile(t, target, name, string(protected[name]))
	}
	bundle, err := zip.NewReader(bytes.NewReader(good), int64(len(good)))
	if err != nil {
		t.Fatal(err)
	}
	members := make(map[string]string, len(bundle.File))
	for _, file := range bundle.File {
		data, err := fs.ReadFile(bundle, file.Name)
		if err != nil {
			t.Fatal(err)
		}
		members[file.Name] = string(data)
	}
	members["archives/"+pin.SHA256+".zip"] = "changed package bytes"
	writeWorkspaceFile(t, target, "damaged.zip", string(packageFixtureArchive(t, members)))
	requireFailure(target, ExitPackageFailure, "SHA-256 mismatch", "source-bundle", "import", "damaged.zip")
	for _, name := range []string{packagesource.CachePath, "vendor", ".fairyc-fetch.lock"} {
		if _, err := os.Lstat(filepath.Join(target, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Fatalf("invalid bundle changed %s: %v", name, err)
		}
	}
	writeWorkspaceFile(t, target, "sources.zip", string(good))
	writeWorkspaceFile(t, target, packagesource.FileName, string(protected[packagesource.FileName])+"\n")
	requireFailure(target, ExitPackageFailure, "hashes differ", "source-bundle", "import", "sources.zip")
	writeWorkspaceFile(t, target, packagesource.FileName, string(protected[packagesource.FileName]))

	// A conflict in the second cache slot must prevent publication of the first.
	const existingCacheBytes = "incomplete cached archive"
	cacheFile := pin.SHA256 + ".zip"
	cachePath := packagesource.CachePath + "/" + cacheFile
	writeWorkspaceFile(t, target, cachePath, existingCacheBytes)
	requireFailure(target, ExitPackageFailure, "source cache conflicts with source bundle: vendor/offset", "source-bundle", "import", "sources.zip")
	entries, err := os.ReadDir(filepath.Join(target, filepath.FromSlash(packagesource.CachePath)))
	if err != nil || len(entries) != 1 || entries[0].Name() != cacheFile {
		t.Fatalf("cache conflict left unexpected files: %v (%v)", entries, err)
	}
	if got := readSourceFixture(t, target, cachePath); string(got) != existingCacheBytes {
		t.Fatalf("cache conflict replaced existing bytes: %q", got)
	}
	if _, err := os.Lstat(filepath.Join(target, ".fairyc-fetch.lock")); !os.IsNotExist(err) {
		t.Fatalf("cache conflict did not release the fetch lock: %v", err)
	}
	if err := os.Remove(filepath.Join(target, filepath.FromSlash(cachePath))); err != nil {
		t.Fatal(err)
	}

	want := publicCLIObservation{stdout: "source bundle imported: sources.zip (2 archive(s))\n"}
	requirePublicCLIObservation(t, run(target, "source-bundle", "import", "sources.zip"), want)
	requirePublicCLIObservation(t, run(target, "source-bundle", "import", "sources.zip"), want)
	if _, err := os.Lstat(filepath.Join(target, "vendor")); !os.IsNotExist(err) {
		t.Fatalf("bundle import installed a source tree: %v", err)
	}
	requireOK(target, "fetch", "--locked", "--offline")
	requireOK(target, "check", "--locked")
	for name, before := range protected {
		if !bytes.Equal(readSourceFixture(t, target, name), before) {
			t.Fatalf("operation changed %s", name)
		}
	}
	if compiler != "" || os.Getenv("FAIRYC_RUN_SOURCE_BUNDLE_NATIVE") != "" {
		if runtime.GOOS != "windows" {
			requireOK(target, "lock", "--native")
		}
		args, _ := releaseNativeArgs(t, run, target, "build")
		requireOK(target, args...)
		host, err := cdriver.HostNativeTarget()
		if err != nil {
			t.Fatal(err)
		}
		native, _ := cdriver.LookupNativeTarget(host)
		executable := filepath.Join(target, "build", "math"+native.ExecutableSuffix)
		requirePublicCLIObservation(t, observePublicCLI(t, target, executable), publicCLIObservation{status: 42})
	}
}
