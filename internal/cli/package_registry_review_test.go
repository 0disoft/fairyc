package cli

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
)

func TestRegistryUpdateReview(t *testing.T) {
	proveRegistryUpdateReview(t, "")
}

func TestReleaseInstalledRegistryUpdateReview(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted compiler")
	}
	proveRegistryUpdateReview(t, compiler)
}

func proveRegistryUpdateReview(t *testing.T, compiler string) {
	t.Helper()
	root := remoteCLIWorkspace(t)
	manifest := string(readSourceFixture(t, root, "fairy.toml"))
	manifest = strings.Replace(manifest, `members=["vendor/math"]`, `members=["libs/local","vendor/math","vendor/offset"]`, 1)
	manifest += "\n[dependencies.local]\npath=\"libs/local\"\nversion=\"1.0.0\"\nfeatures=[]\n"
	manifest += "\n[dependencies.offset]\npath=\"vendor/offset\"\nversion=\"1.0.0\"\nfeatures=[]\n"
	writeWorkspaceFile(t, root, "fairy.toml", "# Keep this comment and the exact original bytes.\n"+manifest)
	writeWorkspaceFile(t, root, "libs/local/fairy.toml",
		"schema=\"fairyc.manifest/v1\"\n[package]\nuid=\"example.local\"\nname=\"local\"\nversion=\"1.0.0\"\nlanguage=\"fairyc-language/20\"\nsource=\"nested/src\"\n")
	writeWorkspaceFile(t, root, "libs/local/nested/src/local.fy", "module local; pub fn i32 value(){return 0;}\n")
	writeWorkspaceFile(t, root, "src/main.fy", "module main; import math as m; import local as local; fn i32 main(){return m::value() + local::value();}\n")
	plan, err := packagesource.Parse(readSourceFixture(t, root, packagesource.FileName))
	if err != nil {
		t.Fatal(err)
	}
	old := plan.Packages[0]
	offset := packageFixtureArchive(t, map[string]string{
		"fairy.toml":    "schema=\"fairyc.manifest/v1\"\n[package]\nuid=\"example.offset\"\nname=\"offset\"\nversion=\"1.0.0\"\nlanguage=\"fairyc-language/20\"\nsource=\"src\"\n",
		"src/offset.fy": "module offset;pub fn i32 value(){return 0;}\n",
	})
	offsetDigest := sha256.Sum256(offset)
	unchanged := packagesource.Pin{Path: "vendor/offset", PackageUID: "example.offset", Version: "1.0.0",
		URL: "https://packages.example/offset.zip", SHA256: hex.EncodeToString(offsetDigest[:])}
	plan.Packages = append(plan.Packages, unchanged)
	writeWorkspaceFile(t, root, packagesource.FileName, string(preparationJSON(t, plan)))
	writeWorkspaceFile(t, root, packagesource.CachePath+"/"+unchanged.SHA256+".zip", string(offset))
	runAt := func(workspace string, args ...string) publicCLIObservation {
		t.Helper()
		if compiler != "" {
			return observePublicCLI(t, workspace, compiler, args...)
		}
		code, stdout, stderr := runForTest(args, workspace)
		return publicCLIObservation{status: code, stdout: stdout, stderr: stderr}
	}
	run := func(args ...string) publicCLIObservation { return runAt(root, args...) }
	for _, args := range [][]string{{"experimental", "fetch-packages", "--offline"}, {"check"}} {
		if got := run(args...); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("prepare workspace %v: %+v", args, got)
		}
	}
	localFiles := []string{"src/main.fy", "libs/local/fairy.toml", "libs/local/nested/src/local.fy"}
	before := map[string][]byte{}
	for _, name := range append([]string{
		"fairy.toml", packagesource.FileName, lockfile.FileName, "vendor/math/src/math.fy",
		packagesource.CachePath + "/" + old.SHA256 + ".zip", packagesource.CachePath + "/" + unchanged.SHA256 + ".zip",
	}, localFiles...) {
		before[name] = readSourceFixture(t, root, name)
	}
	publish, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	trust := packagesource.RegistryTrust{Schema: packagesource.RegistryTrustSchema, MinimumSequence: 7,
		Keys: []packagesource.RegistryKey{{ID: "fixture", PublicKey: hex.EncodeToString(publish)}}}
	writeWorkspaceFile(t, root, "trust.json", string(preparationJSON(t, trust)))
	nextRelease := func(version, source string) (packagesource.RegistryRelease, []byte) {
		returnMath := string(readSourceFixture(t, root, "vendor/math/fairy.toml"))
		data := packageFixtureArchive(t, map[string]string{
			"fairy.toml":  strings.Replace(returnMath, old.Version, version, 1),
			"src/math.fy": source,
		})
		digest := sha256.Sum256(data)
		return packagesource.RegistryRelease{PackageUID: old.PackageUID, Version: version,
			URL: "https://packages.example/math-" + version + ".zip", SHA256: hex.EncodeToString(digest[:])}, data
	}
	next, source := nextRelease("1.1.0", "module math; pub fn i32 value(){return 43;}\n")
	bad, incompatible := nextRelease("1.2.0", "module math; pub fn i32 different(){return 43;}\n")
	catalog := packagesource.RegistryCatalog{Schema: packagesource.RegistryCatalogSchema, Sequence: 7,
		Expires: time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format(time.RFC3339), Packages: []packagesource.RegistryRelease{
			{PackageUID: old.PackageUID, Version: old.Version, URL: old.URL, SHA256: old.SHA256}, next, bad,
			{PackageUID: unchanged.PackageUID, Version: unchanged.Version, URL: unchanged.URL, SHA256: unchanged.SHA256},
		}}
	catalogBytes := preparationJSON(t, catalog)
	signed := ed25519.Sign(key, append([]byte(packagesource.RegistrySignatureDomain), catalogBytes...))
	signature := preparationJSON(t, packagesource.RegistrySignature{Schema: packagesource.RegistrySignatureSchema, KeyID: "fixture", Signature: hex.EncodeToString(signed)})
	writeWorkspaceFile(t, root, "catalog.json", string(catalogBytes))
	writeWorkspaceFile(t, root, "signature.json", string(signature))
	request := func(version string) {
		t.Helper()
		req := packagesource.RegistryRequests{Schema: packagesource.RegistryRequestsSchema, Packages: []packagesource.RegistryRequest{
			{Path: old.Path, PackageUID: old.PackageUID, Version: version},
			{Path: unchanged.Path, PackageUID: unchanged.PackageUID, Version: unchanged.Version},
		}}
		writeWorkspaceFile(t, root, "requests.json", string(preparationJSON(t, req)))
	}
	args := []string{"experimental", "registry-update-review", "trust.json", "catalog.json", "signature.json", "requests.json"}
	fail := func(status int, text string) {
		t.Helper()
		if got := run(args...); got.status != status || got.stdout != "" || !strings.Contains(got.stderr, text) {
			t.Fatalf("expected %s: %+v", text, got)
		}
	}
	request(next.Version)
	fail(ExitPackageFailure, "offline source cache miss")
	nextArchive := packagesource.CachePath + "/" + next.SHA256 + ".zip"
	writeWorkspaceFile(t, root, nextArchive, string(source))
	before[nextArchive] = source
	success := run(args...)
	if success.status != ExitSuccess || success.stderr != "" {
		t.Fatalf("review: %+v", success)
	}
	requirePublicCLIObservation(t, run(args...), success)
	writeWorkspaceFile(t, root, "vendor/offset/extra.txt", "local file outside the locked source digest")
	fail(ExitPackageFailure, "unchanged source differs")
	if err := os.Remove(filepath.Join(root, "vendor", "offset", "extra.txt")); err != nil {
		t.Fatal(err)
	}
	var review registryUpdateReview
	if err := json.Unmarshal([]byte(success.stdout), &review); err != nil {
		t.Fatal(err)
	}
	if review.Schema != "fairyc.registry-update-review/v1" ||
		review.Manifest != (registryManifestChange{"math", old.Path, old.Version, next.Version}) ||
		len(review.Proposal.Changes) != 1 || review.Proposal.Changes[0].After.SHA256 != next.SHA256 ||
		review.Lock.BeforeSHA256 != fmt.Sprintf("%x", sha256.Sum256(before[lockfile.FileName])) ||
		review.Lock.BeforeSHA256 == review.Lock.AfterSHA256 || !strings.HasSuffix(review.Check, "lock verified") {
		t.Fatalf("unexpected review: %+v", review)
	}
	revised, err := lockfile.Parse(review.Lock.After)
	if err != nil {
		t.Fatal(err)
	}
	// The report embeds a JSON value. Reconstruct the canonical lock file,
	// including its newline, before comparing the file digest.
	replayLock, err := lockfile.Marshal(revised)
	if err != nil {
		t.Fatal(err)
	}
	if review.Lock.AfterSHA256 != fmt.Sprintf("%x", sha256.Sum256(replayLock)) {
		t.Fatal("proposed lock differs from the reported file digest")
	}
	found := false
	for _, pkg := range revised.Packages {
		if pkg.LocalPath == old.Path && pkg.Version == next.Version {
			found = true
		}
	}
	if !found {
		t.Fatalf("proposed lock is missing the updated package: %s", review.Lock.After)
	}
	// Replay the proposed lock against a freshly restored tree through the
	// public locked-check path, independently of the review's loaded snapshot.
	replay := t.TempDir()
	oldBinding := "[dependencies.math]\npath=\"vendor/math\"\nversion=\"1.0.0\""
	newBinding := "[dependencies.math]\npath=\"vendor/math\"\nversion=\"1.1.0\""
	newRootManifest := strings.Replace(string(before["fairy.toml"]), oldBinding, newBinding, 1)
	if newRootManifest == string(before["fairy.toml"]) {
		t.Fatal("missing dependency binding in the replay fixture")
	}
	writeWorkspaceFile(t, replay, "fairy.toml", newRootManifest)
	writeWorkspaceFile(t, replay, packagesource.FileName, string(preparationJSON(t, review.Proposal.Resolution.SourcePlan)))
	writeWorkspaceFile(t, replay, lockfile.FileName, string(replayLock))
	for _, name := range localFiles {
		writeWorkspaceFile(t, replay, name, string(before[name]))
	}
	writeWorkspaceFile(t, replay, nextArchive, string(source))
	offsetArchive := packagesource.CachePath + "/" + unchanged.SHA256 + ".zip"
	writeWorkspaceFile(t, replay, offsetArchive, "corrupt archive")
	if got := runAt(replay, "fetch", "--locked", "--offline"); got.status != ExitPackageFailure ||
		got.stdout != "" || !strings.Contains(got.stderr, "fetch vendor/offset: source archive SHA-256 mismatch") {
		t.Fatalf("unexpected rejected replay fetch: %+v", got)
	}
	if _, err := os.Lstat(filepath.Join(replay, "vendor", "math")); !os.IsNotExist(err) {
		t.Fatalf("a failed later archive must leave earlier members unpublished: %v", err)
	}
	writeWorkspaceFile(t, replay, offsetArchive, string(offset))
	requirePublicCLIObservation(t, runAt(replay, "fetch", "--locked", "--offline"), publicCLIObservation{
		stdout: "packages fetched: 2 package(s), 0 downloaded, 2 cache hit(s), 2 installed, 0 reused\n",
	})
	requirePublicCLIObservation(t, runAt(replay, "check", "--locked"), publicCLIObservation{stdout: review.Check + "\n"})
	if !bytes.Equal(readSourceFixture(t, replay, lockfile.FileName), replayLock) {
		t.Fatal("independent locked check changed the proposed lock")
	}
	legacy := run("experimental", "registry-update", "trust.json", "catalog.json", "signature.json", "requests.json", packagesource.FileName)
	if legacy.status != ExitSuccess || legacy.stdout != string(preparationJSON(t, review.Proposal))+"\n" || legacy.stderr != "" {
		t.Fatalf("legacy proposal changed: %+v", legacy)
	}
	request("^1.0.0")
	fail(ExitPackageFailure, "exact requested version")
	request(bad.Version)
	writeWorkspaceFile(t, root, packagesource.CachePath+"/"+bad.SHA256+".zip", string(incompatible))
	fail(ExitSourceDiagnostics, "E0101")
	request(next.Version)
	writeWorkspaceFile(t, root, "catalog.json", string(catalogBytes)+" ")
	fail(ExitPackageFailure, "signature")
	for name, data := range before {
		if !bytes.Equal(readSourceFixture(t, root, name), data) {
			t.Fatalf("registry review changed %s", name)
		}
	}
	if got := run("check", "--locked"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("original lock after review: %+v", got)
	}
}
