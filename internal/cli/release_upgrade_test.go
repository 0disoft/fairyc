package cli

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
)

func TestReleaseInstalledUpgrade(t *testing.T) {
	candidate := os.Getenv("FAIRYC_RELEASE_COMPILER")
	baseline := os.Getenv("FAIRYC_UPGRADE_BASELINE_COMPILER")
	if candidate == "" || baseline == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER and FAIRYC_UPGRADE_BASELINE_COMPILER to extracted compilers")
	}
	if !filepath.IsAbs(candidate) || !filepath.IsAbs(baseline) || candidate == baseline {
		t.Fatal("upgrade requires distinct, absolute baseline and candidate executable paths")
	}
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	native, _ := cdriver.LookupNativeTarget(host)
	release := observePublicCLI(t, t.TempDir(), baseline, "--release-version")
	expectedSDK := map[string]string{"v0.31.0": "0.0.0-stage0.89", "v0.39.0": "0.9.0"}[strings.TrimSpace(release.stdout)]
	if release.status != ExitSuccess || release.stderr != "" || expectedSDK == "" {
		t.Fatalf("unexpected baseline release: %+v", release)
	}
	if got := observePublicCLI(t, t.TempDir(), baseline, "--version"); got.status != ExitSuccess ||
		got.stderr != "" || !strings.Contains(got.stdout, "sdk: fairyc-sdk-stdlib/0 "+expectedSDK+"\n") {
		t.Fatalf("unexpected baseline compiler: %+v", got)
	}

	t.Run("locked application and JSON", func(t *testing.T) {
		fixture := preview6FileSearch()
		pin := readSourceFixture(t, filepath.Join("testdata", "compatibility"), "stage0.89-file-search.lock")
		root := copyLockedFileSearch(t, fixture, pin)
		check := observePublicCLI(t, root, baseline, "check", "--locked", "--json")
		var report checkJSONReport
		if check.status != ExitSuccess || check.stderr != "" || json.Unmarshal([]byte(check.stdout), &report) != nil ||
			report.SchemaVersion != "fairyc.check-report/v1" || report.Status != "ok" ||
			report.Lock == nil || *report.Lock != "verified" || report.Summary == nil {
			t.Fatalf("baseline JSON check: %+v", check)
		}

		wantTests := requireUpgradeSuccess(t, root, baseline, "test", "--locked")
		if !strings.HasSuffix(wantTests, "test result: ok. 3 passed; 0 failed; lock verified\n") {
			t.Fatalf("unexpected baseline tests: %s", wantTests)
		}
		original := root
		root = migrateInstalledCopy(t, original, candidate)
		// The current SDK supplies a different number of MIR functions.
		current := observePublicCLI(t, root, candidate, "check", "--json", "--locked")
		var migrated checkJSONReport
		if json.Unmarshal([]byte(current.stdout), &migrated) != nil || migrated.Summary == nil || migrated.Summary.MIRFunctions <= 0 {
			t.Fatalf("invalid migrated report: %+v", current)
		}
		code, local, diag := runForTest([]string{"check", "--json", "--locked"}, root)
		if code != 0 || diag != "" || local != current.stdout {
			t.Fatalf("installed report differs from current compiler: %s %s", local, diag)
		}
		report.Summary.MIRFunctions = migrated.Summary.MIRFunctions
		expected, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		requirePublicCLIObservation(t, current, publicCLIObservation{stdout: string(expected) + "\n"})
		if runtime.GOOS != "windows" {
			requireUpgradeSuccess(t, root, candidate, "prepare", "--release")
		}
		requirePublicCLIObservation(t, observePublicCLI(t, root, candidate, "test", "--locked"),
			publicCLIObservation{stdout: wantTests})
		artifact := "build/file-search" + native.ExecutableSuffix
		args, state := installedNativeArgs(t, root, candidate, "build", "--release")
		requirePublicCLIObservation(t, observePublicCLI(t, root, candidate, args...),
			publicCLIObservation{stdout: fmt.Sprintf("built: %s (%s, release, lock %s)\n", artifact, host, state)})
		want := publicCLIObservation{stdout: "lines=4 matches=2\n"}
		requirePublicCLIObservation(t, observePublicCLI(t, root, filepath.Join(root, filepath.FromSlash(artifact)), "sample.txt"), want)
		run, _ := installedNativeArgs(t, root, candidate, "run", "--release")
		requirePublicCLIObservation(t, observePublicCLI(t, root, candidate, append(run, "--", filepath.Join(root, "sample.txt"))...), want)
		rollbackInstalledCopy(t, original, root, candidate)
		requirePublicCLIObservation(t, observePublicCLI(t, root, baseline, "check", "--locked", "--json"), check)
		requirePublicCLIObservation(t, observePublicCLI(t, root, baseline, "test", "--locked"), publicCLIObservation{stdout: wantTests})
		requireFileSearchSourcesUnchanged(t, root, fixture)
	})

	t.Run("old C header and new library", func(t *testing.T) {
		root := cABICopyExample(t, "c_record_library", "records")
		useLegacyManifest(t, root)
		requireUpgradeSuccess(t, root, baseline, "check")
		lock := readSourceFixture(t, root, lockfile.FileName)
		bundleMember := func(compiler, name string) *zip.ReadCloser {
			t.Helper()
			output := "build/" + name + ".zip"
			args := []string{"build-lib", "--locked", "--release", "--abi-records", "--abi-report", "--output", output}
			for _, export := range cABIRecordExports("records::") {
				args = append(args, "--export", export.Function+"="+export.Symbol)
			}
			requireUpgradeSuccess(t, root, compiler, args...)
			bundle, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(output)))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = bundle.Close() })
			return bundle
		}
		member := func(bundle *zip.ReadCloser, name string) []byte {
			t.Helper()
			data, err := fs.ReadFile(bundle, name)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		old := bundleMember(baseline, "baseline")
		original := root
		root = migrateInstalledCopy(t, original, candidate)
		migratedLock := readSourceFixture(t, root, lockfile.FileName)
		next := bundleMember(candidate, "candidate")
		if !bytes.Equal(readSourceFixture(t, root, lockfile.FileName), migratedLock) {
			t.Fatal("candidate library build changed source lock")
		}
		writeWorkspaceFile(t, root, "baseline-abi.json", string(member(old, "fairyc_abi.json")))
		writeWorkspaceFile(t, root, "candidate-abi.json", string(member(next, "fairyc_abi.json")))
		requirePublicCLIObservation(t, observePublicCLI(t, root, candidate, "abi-diff", "baseline-abi.json", "candidate-abi.json"),
			publicCLIObservation{stdout: "C ABI unchanged\n"})
		name := "libfairyc_exports.a"
		if native.ExecutableSuffix == ".exe" {
			name = "fairyc_exports.lib"
		}
		proveCABIConsumer(t, host, root, string(member(old, cbackend.CABIHeader)), name,
			member(next, name), "C ABI record consumer passed\n")
		rollbackInstalledCopy(t, original, root, candidate)
		if !bytes.Equal(readSourceFixture(t, root, lockfile.FileName), lock) {
			t.Fatal("library builds changed the baseline lock")
		}
	})

	t.Run("old review and build evidence", func(t *testing.T) {
		proveUpgradeReview(t, baseline, candidate, native.ExecutableSuffix)
	})
}

func requireUpgradeSuccess(t *testing.T, root, executable string, args ...string) string {
	t.Helper()
	got := observePublicCLI(t, root, executable, args...)
	if got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("%s %v: %+v", executable, args, got)
	}
	return got.stdout
}

func proveUpgradeReview(t *testing.T, baseline, candidate, executableSuffix string) {
	t.Helper()
	sender := remoteCLIWorkspaceForLanguage(t, "fairyc-language/20")
	rootManifest := string(readSourceFixture(t, sender, "fairy.toml"))
	rootManifest = strings.Replace(rootManifest, `members=["vendor/math"]`, `members=["vendor/math","vendor/offset"]`, 1)
	rootManifest += "\n[dependencies.offset]\npath=\"vendor/offset\"\nversion=\"1.0.0\"\nfeatures=[]\n"
	writeWorkspaceFile(t, sender, "fairy.toml", rootManifest)
	writeWorkspaceFile(t, sender, "src/main.fy", `module main;
import math as math;
import offset as offset;
import std::io as io;
@effects(console) fn i32 main(){return if(io::write_i32(math::value() + offset::value()).is_ok){0}else{1};}
`)
	plan, err := packagesource.Parse(readSourceFixture(t, sender, packagesource.FileName))
	if err != nil {
		t.Fatal(err)
	}
	offsetManifest := `schema="fairyc.manifest/v1"
[package]
uid="example.offset"
name="offset"
version="1.0.0"
language="fairyc-language/20"
source="src"
`
	offset := packageFixtureArchive(t, map[string]string{
		"fairy.toml":    offsetManifest,
		"src/offset.fy": "module offset;pub fn i32 value(){return 3;}\n",
	})
	digest := fmt.Sprintf("%x", sha256.Sum256(offset))
	writeWorkspaceFile(t, sender, packagesource.CachePath+"/"+digest+".zip", string(offset))
	plan.Packages = append(plan.Packages, packagesource.Pin{Path: "vendor/offset", PackageUID: "example.offset",
		Version: "1.0.0", URL: "https://packages.example/offset-1.0.0.zip", SHA256: digest})
	writeWorkspaceFile(t, sender, packagesource.FileName, string(preparationJSON(t, plan)))
	requireUpgradeSuccess(t, sender, baseline, "experimental", "fetch-packages", "--offline")
	requireUpgradeSuccess(t, sender, baseline, "check")

	const version = "1.1.0"
	var releases []packagesource.RegistryRelease
	requests := packagesource.RegistryRequests{Schema: packagesource.RegistryRequestsSchema}
	for i, pin := range plan.Packages {
		module := filepath.Base(pin.Path)
		manifest := string(readSourceFixture(t, sender, pin.Path+"/fairy.toml"))
		update := packageFixtureArchive(t, map[string]string{
			"fairy.toml":            strings.Replace(manifest, pin.Version, version, 1),
			"src/" + module + ".fy": fmt.Sprintf("module %s;pub fn i32 value(){return %d;}\n", module, []int{43, 5}[i]),
		})
		digest := fmt.Sprintf("%x", sha256.Sum256(update))
		writeWorkspaceFile(t, sender, packagesource.CachePath+"/"+digest+".zip", string(update))
		releases = append(releases,
			packagesource.RegistryRelease{PackageUID: pin.PackageUID, Version: pin.Version, URL: pin.URL, SHA256: pin.SHA256},
			packagesource.RegistryRelease{PackageUID: pin.PackageUID, Version: version,
				URL: "https://packages.example/" + module + "-1.1.0.zip", SHA256: digest})
		requests.Packages = append(requests.Packages, packagesource.RegistryRequest{Path: pin.Path, PackageUID: pin.PackageUID, Version: version})
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	catalog := preparationJSON(t, packagesource.RegistryCatalog{
		Schema: packagesource.RegistryCatalogSchema, Sequence: 1,
		Expires:  time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format(time.RFC3339),
		Packages: releases,
	})
	signature := ed25519.Sign(private, append([]byte(packagesource.RegistrySignatureDomain), catalog...))
	trust := packagesource.RegistryTrust{Schema: packagesource.RegistryTrustSchema, MinimumSequence: 1,
		Keys: []packagesource.RegistryKey{{ID: "fixture", PublicKey: hex.EncodeToString(public)}}}
	writeWorkspaceFile(t, sender, "trust.json", string(preparationJSON(t, trust)))
	writeWorkspaceFile(t, sender, "catalog.json", string(catalog))
	writeWorkspaceFile(t, sender, "signature.json", string(preparationJSON(t, packagesource.RegistrySignature{
		Schema: packagesource.RegistrySignatureSchema, KeyID: "fixture", Signature: hex.EncodeToString(signature),
	})))
	writeWorkspaceFile(t, sender, "requests.json", string(preparationJSON(t, requests)))
	const archive = "build/review.zip"
	export := requireUpgradeSuccess(t, sender, baseline, "review-bundle", "export", "trust.json", "catalog.json", "signature.json", "requests.json", archive)
	review := readSourceFixture(t, sender, archive)
	hash := fmt.Sprintf("%x", sha256.Sum256(review))
	var exported registryReviewExportReceipt
	if err := json.Unmarshal([]byte(export), &exported); err != nil || exported.SHA256 != hash {
		t.Fatalf("baseline export receipt does not describe its ZIP: %v, %s", err, export)
	}
	const oldWorkspace = "build/baseline-review"
	oldJSON := requireUpgradeSuccess(t, sender, baseline, "review-bundle", "replay", "trust.json", archive, hash, "--workspace", oldWorkspace, "--build")
	oldRoot := filepath.Join(sender, filepath.FromSlash(oldWorkspace))
	oldReceipt := readSourceFixture(t, oldRoot, registryReviewBuildPath)
	var built registryReviewBuildReceipt
	if err := json.Unmarshal(oldReceipt, &built); err != nil || oldJSON != string(oldReceipt) || built.BundleSHA256 != hash {
		t.Fatalf("baseline build receipt is inconsistent: %v, %s", err, oldReceipt)
	}
	want := fmt.Sprintf("verified reviewed build: %s (%s)\nartifact SHA-256: %s\n",
		built.Build.Artifact.Path, built.Build.Target, built.Build.Artifact.SHA256)
	verify := func(compiler string) {
		t.Helper()
		requirePublicCLIObservation(t, observePublicCLI(t, sender, compiler, "review-bundle", "verify-build", archive,
			fmt.Sprintf("%x", sha256.Sum256(oldReceipt)), "--workspace", oldWorkspace), publicCLIObservation{stdout: want})
	}
	verify(baseline)
	verify(candidate)
	receiptDigest := fmt.Sprintf("%x", sha256.Sum256(oldReceipt))
	requireUpgradeSuccess(t, sender, candidate, "review-bundle", "pack-build", archive, receiptDigest, "build/legacy-handoff.zip", "--workspace", oldWorkspace)
	requirePublicCLIObservation(t, observePublicCLI(t, sender, candidate, "review-bundle", "verify-handoff", "build/legacy-handoff.zip", receiptDigest), publicCLIObservation{stdout: want})
	if got := observePublicCLI(t, oldRoot, candidate, "check", "--locked"); got.status != ExitPackageFailure {
		t.Fatalf("archived lock admitted as current: %+v", got)
	}
	recipient := t.TempDir()
	files := []string{"fairy.toml", lockfile.FileName, packagesource.FileName, "src/main.fy", "trust.json",
		"vendor/math/fairy.toml", "vendor/math/src/math.fy", "vendor/offset/fairy.toml", "vendor/offset/src/offset.fy", archive}
	for _, name := range files {
		writeWorkspaceFile(t, recipient, name, string(readSourceFixture(t, sender, name)))
	}
	const newWorkspace = "build/candidate-review"
	requireUpgradeSuccess(t, recipient, candidate, "review-bundle", "replay", "trust.json", archive, hash, "--workspace", newWorkspace)
	newRoot := filepath.Join(recipient, filepath.FromSlash(newWorkspace))
	if !bytes.Equal(readSourceFixture(t, newRoot, lockfile.FileName), readSourceFixture(t, oldRoot, lockfile.FileName)) {
		t.Fatal("candidate replay changed the reviewed lock")
	}
	// Preserve the signed workspace exactly. Only the working copy is migrated.
	archived := newRoot
	newRoot = migrateInstalledCopy(t, archived, candidate)
	if runtime.GOOS != "windows" {
		requireUpgradeSuccess(t, newRoot, candidate, "prepare")
	}
	build, _ := installedNativeArgs(t, newRoot, candidate, "build")
	requireUpgradeSuccess(t, newRoot, candidate, build...)
	requirePublicCLIObservation(t, observePublicCLI(t, newRoot, filepath.Join(newRoot, "build", "math"+executableSuffix)),
		publicCLIObservation{stdout: "48"})
	rollbackInstalledCopy(t, archived, newRoot, candidate)
	verify(baseline)
	verify(candidate)
	for _, name := range files {
		if !bytes.Equal(readSourceFixture(t, recipient, name), readSourceFixture(t, sender, name)) {
			t.Fatalf("offline replay changed %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(recipient, filepath.FromSlash(packagesource.CachePath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("offline replay changed the receiving workspace cache: %v", err)
	}
}

func useLegacyManifest(t *testing.T, root string) {
	t.Helper()
	old := string(readSourceFixture(t, root, "fairy.toml"))
	if strings.Count(old, "fairyc-language/21") != 1 {
		t.Fatal("expected current fixture manifest")
	}
	writeWorkspaceFile(t, root, "fairy.toml", strings.Replace(old, "fairyc-language/21", "fairyc-language/20", 1))
}
