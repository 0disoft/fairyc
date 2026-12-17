package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/packagesource"
)

func remoteCLIWorkspace(t *testing.T) string {
	t.Helper()
	return remoteCLIWorkspaceForLanguage(t, "fairyc-language/21")
}

func remoteCLIWorkspaceForLanguage(t *testing.T, language string) string {
	t.Helper()
	root := t.TempDir()
	member := `schema="fairyc.manifest/v1"
[package]
uid="example.math"
name="math"
version="1.0.0"
language="` + language + `"
source="src"
`
	manifest := strings.Replace(member, `uid="example.math"`, `uid="example.app"`, 1) + "[workspace]\nmembers=[\"vendor/math\"]\n[dependencies.math]\npath=\"vendor/math\"\nversion=\"1.0.0\"\nfeatures=[]\n"
	writeWorkspaceFile(t, root, "fairy.toml", manifest)
	writeWorkspaceFile(t, root, "src/main.fy", "module main;import math as m;fn i32 main(){return m::value();}\n")
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, body := range map[string]string{"fairy.toml": member, "src/math.fy": "module math;pub fn i32 value(){return 42;}\n"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(out.Bytes())
	digest := hex.EncodeToString(sum[:])
	plan := packagesource.Plan{Schema: packagesource.Schema, Packages: []packagesource.Pin{{Path: "vendor/math", PackageUID: "example.math", Version: "1.0.0", URL: "https://packages.example/math.zip", SHA256: digest}}}
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, packagesource.FileName, string(data))
	writeWorkspaceFile(t, root, packagesource.CachePath+"/"+digest+".zip", out.String())
	return root
}

func TestRemotePackageCLIOfflineLockAndFailures(t *testing.T) {
	root := remoteCLIWorkspace(t)
	for _, install := range []int{1, 0} {
		code, out, err := runForTest([]string{"experimental", "fetch-packages", "--offline"}, root)
		if code != 0 || err != "" || !strings.Contains(out, "1 cache hit(s)") {
			t.Fatalf("fetch: %d %q %q", code, out, err)
		}
		if install == 1 && !strings.Contains(out, "1 installed") {
			t.Fatal(out)
		}
		if install == 0 && !strings.Contains(out, "1 reused") {
			t.Fatal(out)
		}
	}
	if code, out, diag := runForTest([]string{"check"}, root); code != ExitSuccess || diag != "" || !strings.Contains(out, "lock unlocked") {
		t.Fatalf("unlocked check: %d %q %q", code, out, diag)
	}
	if _, err := os.Lstat(filepath.Join(root, "fairy.lock")); !os.IsNotExist(err) {
		t.Fatalf("fetch or check created a lock: %v", err)
	}
	if code, out, diag := runForTest([]string{"check", "--locked"}, root); code != ExitPackageFailure || out != "" || !strings.Contains(diag, "requires a valid fairy.lock") {
		t.Fatalf("missing lock: %d %q %q", code, out, diag)
	}
	if code, out, diag := runForTest([]string{"lock"}, root); code != ExitSuccess || out != "lock updated\n" || diag != "" {
		t.Fatalf("lock: %d %q %q", code, out, diag)
	}
	if code, out, diag := runForTest([]string{"check", "--locked"}, root); code != ExitSuccess || diag != "" || !strings.Contains(out, "lock verified") {
		t.Fatalf("locked check: %d %q %q", code, out, diag)
	}
	lockBefore, err := os.ReadFile(filepath.Join(root, "fairy.lock"))
	if err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runForTest([]string{"experimental", "fetch-packages", "--offline"}, root)
	if code != 0 || stderr != "" {
		t.Fatalf("fetch locked tree: %d %q %q", code, out, stderr)
	}
	lockAfter, err := os.ReadFile(filepath.Join(root, "fairy.lock"))
	if err != nil || !bytes.Equal(lockBefore, lockAfter) {
		t.Fatal("fetch changed graph lock")
	}
	writeWorkspaceFile(t, root, "vendor/math/src/math.fy", "module math;pub fn i32 value(){return 41;}\n")
	code, out, stderr = runForTest([]string{"experimental", "fetch-packages", "--offline"}, root)
	if code != ExitPackageFailure || out != "" || !strings.Contains(stderr, "differs from pinned archive") {
		t.Fatalf("conflict: %d %q %q", code, out, stderr)
	}
	code, _, _ = runForTest([]string{"check", "--locked"}, root)
	if code != ExitPackageFailure {
		t.Fatal("old graph lock accepted changed dependency")
	}
	for _, args := range [][]string{{"--locked"}, {"--offline", "--offline"}, {"--force"}} {
		code, out, _ := runForTest(append([]string{"experimental", "fetch-packages"}, args...), t.TempDir())
		if code != ExitInvalidInvocation || out != "" {
			t.Fatal("invalid fetch invocation accepted")
		}
	}
	code, out, _ = runForTest([]string{"experimental", "fetch-packages", "--offline"}, t.TempDir())
	if code != ExitPackageFailure || out != "" {
		t.Fatal("missing source pins accepted")
	}
}

func TestRemotePackageCLIFailureReportsPriorInstallations(t *testing.T) {
	root := remoteCLIWorkspace(t)
	manifest := string(readSourceFixture(t, root, "fairy.toml"))
	writeWorkspaceFile(t, root, "fairy.toml", strings.Replace(manifest, `members=["vendor/math"]`, `members=["vendor/math","vendor/stats"]`, 1))
	plan, err := packagesource.Parse(readSourceFixture(t, root, packagesource.FileName))
	if err != nil {
		t.Fatal(err)
	}
	plan.Packages = append(plan.Packages, packagesource.Pin{
		Path: "vendor/stats", PackageUID: "example.stats", Version: "1.0.0",
		URL: "https://packages.example/stats.zip", SHA256: strings.Repeat("0", 64),
	})
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, packagesource.FileName, string(data))

	args := []string{"experimental", "fetch-packages", "--offline"}
	for _, installed := range []bool{true, false} {
		code, stdout, stderr := runForTest(args, root)
		if code != ExitPackageFailure || stdout != "" || !strings.Contains(stderr, "offline source cache miss: vendor/stats") ||
			strings.Contains(stderr, "1 package(s) installed before failure and retained") != installed {
			t.Fatalf("fetch after install=%v: %d stdout=%q stderr=%q", installed, code, stdout, stderr)
		}
		if source := readSourceFixture(t, root, "vendor/math/src/math.fy"); !bytes.Contains(source, []byte("return 42;")) {
			t.Fatalf("installed source changed: %q", source)
		}
	}
}

func TestRemotePackageCLINative(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "windows" && runtime.GOOS != "linux") {
		t.Skip("existing Windows/Linux amd64 native hosts only")
	}
	if runtime.GOOS == "windows" {
		if _, err := cdriver.ResolveWindowsHostMSVC(); err != nil {
			t.Skipf("MSVC unavailable: %v", err)
		}
	}
	root := remoteCLIWorkspace(t)
	for _, args := range [][]string{{"experimental", "fetch-packages", "--offline"}, {"check"}, {"lock"}, {"check", "--locked"}} {
		code, out, err := runForTest(args, root)
		if code != 0 || err != "" {
			t.Fatalf("prepare: %d %q %q", code, out, err)
		}
	}
	lock := readSourceFixture(t, root, "fairy.lock")
	checkLockedNativeWorkspaceStatus(t, root, 42)
	if !bytes.Equal(lock, readSourceFixture(t, root, "fairy.lock")) {
		t.Fatal("locked execution changed the source lock")
	}
	var stderr bytes.Buffer
	if code := Run([]string{"experimental", "fetch-packages", "--offline"}, root, failingWriter{}, &stderr); code != ExitInternalFailure {
		t.Fatal("fetch output failure hidden")
	}
}

func TestPackageSourceCanceledPublication(t *testing.T) {
	root := remoteCLIWorkspace(t)
	setup := func(args ...string) {
		t.Helper()
		if code, _, diag := runForTest(args, root); code != ExitSuccess {
			t.Fatalf("%v: %d %s", args, code, diag)
		}
	}
	check := func(name, path string, args ...string) {
		t.Run(name, func(t *testing.T) {
			requireCanceledPublication(t, root, args)
			if _, err := os.Lstat(filepath.Join(root, path)); !os.IsNotExist(err) {
				t.Fatalf("canceled %s published %s: %v", name, path, err)
			}
		})
	}
	check("fetch", "vendor/math", "experimental", "fetch-packages", "--offline")
	setup("experimental", "fetch-packages", "--offline")
	setup("lock")
	check("export", "build/canceled.zip", "source-bundle", "export", "build/canceled.zip")
	setup("source-bundle", "export", "build/sources.zip")
	if err := os.Rename(filepath.Join(root, "vendor/math"), filepath.Join(root, "saved-math")); err != nil {
		t.Fatal(err)
	}
	check("restore", "vendor/math", "fetch", "--locked", "--offline")
	if err := os.Rename(filepath.Join(root, packagesource.CachePath), filepath.Join(root, "saved-cache")); err != nil {
		t.Fatal(err)
	}
	check("import", packagesource.CachePath, "source-bundle", "import", "build/sources.zip")
}

// The archive parser corpus retains language 20. Current fetch workspaces
// require all members, including retry and cold download inputs, to use 21.
var currentRemoteLibraryManifest = strings.Replace(remoteLibraryManifest, "fairyc-language/20", "fairyc-language/21", 1)

func TestFetchReferenceManifests(t *testing.T) {
	for _, f := range linuxOfflineFixtures(t)[:2] {
		t.Run(f.name, func(t *testing.T) {
			sample := &linuxOnlineFixture{linuxOfflineFixture: f}
			linuxFetchReference(t, sample, true)
			if string(sample.final["vendor/math/fairy.toml"]) != currentRemoteLibraryManifest {
				t.Fatal("wrong installed manifest")
			}
		})
	}
	if len(linuxFetchCases(t)) == 0 {
		t.Fatal("no fetch reference cases")
	}
}
