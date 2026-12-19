package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/projectmanifest"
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

func twoPackageWorkspace(t *testing.T) (string, packagesource.Plan) {
	t.Helper()
	root := remoteCLIWorkspace(t)
	manifest := string(readSourceFixture(t, root, "fairy.toml"))
	manifest = strings.Replace(manifest, `members=["vendor/math"]`, `members=["libs/local","vendor/math","vendor/offset"]`, 1)
	manifest += "\n[dependencies.local]\npath=\"libs/local\"\nversion=\"1.0.0\"\nfeatures=[]\n"
	manifest += "\n[dependencies.offset]\npath=\"vendor/offset\"\nversion=\"1.0.0\"\nfeatures=[]\n"
	writeWorkspaceFile(t, root, "fairy.toml", "# Keep this comment and the exact original bytes.\n"+manifest)
	writeWorkspaceFile(t, root, "libs/local/fairy.toml",
		"schema=\"fairyc.manifest/v1\"\n[package]\nuid=\"example.local\"\nname=\"local\"\nversion=\"1.0.0\"\nlanguage=\"fairyc-language/21\"\nsource=\"nested/src\"\n")
	writeWorkspaceFile(t, root, "libs/local/nested/src/local.fy", "module local; pub fn i32 value(){return 0;}\n")
	writeWorkspaceFile(t, root, "src/main.fy", "module main; import math as m; import local as local; import offset as offset; fn i32 main(){return m::value() + local::value() + offset::value();}\n")
	plan, err := packagesource.Parse(readSourceFixture(t, root, packagesource.FileName))
	if err != nil {
		t.Fatal(err)
	}
	offset := packageFixtureArchive(t, map[string]string{
		"fairy.toml":    "schema=\"fairyc.manifest/v1\"\n[package]\nuid=\"example.offset\"\nname=\"offset\"\nversion=\"1.0.0\"\nlanguage=\"fairyc-language/21\"\nsource=\"src\"\n",
		"src/offset.fy": "module offset;pub fn i32 value(){return 0;}\n",
	})
	offsetDigest := sha256.Sum256(offset)
	unchanged := packagesource.Pin{Path: "vendor/offset", PackageUID: "example.offset", Version: "1.0.0",
		URL: "https://packages.example/offset.zip", SHA256: hex.EncodeToString(offsetDigest[:])}
	plan.Packages = append(plan.Packages, unchanged)
	writeWorkspaceFile(t, root, packagesource.FileName, string(preparationJSON(t, plan)))
	writeWorkspaceFile(t, root, packagesource.CachePath+"/"+unchanged.SHA256+".zip", string(offset))
	return root, plan
}

func proveRegistryUpdateReview(t *testing.T, compiler string) {
	t.Helper()
	root, plan := twoPackageWorkspace(t)
	old, unchanged := plan.Packages[0], plan.Packages[1]
	runAt := func(workspace string, args ...string) publicCLIObservation {
		t.Helper()
		if compiler != "" {
			return observePublicCLI(t, workspace, compiler, args...)
		}
		code, stdout, stderr := runForTest(args, workspace)
		return publicCLIObservation{status: code, stdout: stdout, stderr: stderr}
	}
	run := func(args ...string) publicCLIObservation { return runAt(root, args...) }
	for _, args := range [][]string{{"experimental", "fetch-packages", "--offline"}, {"check"}, {"lock"}} {
		if got := run(args...); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("prepare workspace %v: %+v", args, got)
		}
	}
	localFiles := []string{"src/main.fy", "libs/local/fairy.toml", "libs/local/nested/src/local.fy"}
	before := map[string][]byte{}
	for _, name := range append([]string{
		"fairy.toml", packagesource.FileName, lockfile.FileName, "vendor/math/fairy.toml", "vendor/math/src/math.fy",
		"vendor/offset/fairy.toml", "vendor/offset/src/offset.fy",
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
	nextRelease := func(pin packagesource.Pin, version, source string) (packagesource.RegistryRelease, []byte) {
		module := path.Base(pin.Path)
		manifest := string(readSourceFixture(t, root, pin.Path+"/fairy.toml"))
		data := packageFixtureArchive(t, map[string]string{
			"fairy.toml":            strings.Replace(manifest, pin.Version, version, 1),
			"src/" + module + ".fy": source,
		})
		digest := sha256.Sum256(data)
		return packagesource.RegistryRelease{PackageUID: pin.PackageUID, Version: version,
			URL: "https://packages.example/" + module + "-" + version + ".zip", SHA256: hex.EncodeToString(digest[:])}, data
	}
	next, source := nextRelease(old, "1.1.0", "module math; pub fn i32 value(){return 43;}\n")
	bad, incompatible := nextRelease(old, "1.2.0", "module math; pub fn i32 different(){return 43;}\n")
	nextOffset, nextOffsetSource := nextRelease(unchanged, "1.1.0", "module offset; pub fn i32 value(){return 2;}\n")
	badOffset, badOffsetSource := nextRelease(unchanged, "1.2.0", "module offset; pub fn i32 different(){return 2;}\n")
	catalog := packagesource.RegistryCatalog{Schema: packagesource.RegistryCatalogSchema, Sequence: 7,
		Expires: time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format(time.RFC3339), Packages: []packagesource.RegistryRelease{
			{PackageUID: old.PackageUID, Version: old.Version, URL: old.URL, SHA256: old.SHA256}, next, bad,
			{PackageUID: unchanged.PackageUID, Version: unchanged.Version, URL: unchanged.URL, SHA256: unchanged.SHA256}, nextOffset, badOffset,
		}}
	catalogBytes := preparationJSON(t, catalog)
	signed := ed25519.Sign(key, append([]byte(packagesource.RegistrySignatureDomain), catalogBytes...))
	signature := preparationJSON(t, packagesource.RegistrySignature{Schema: packagesource.RegistrySignatureSchema, KeyID: "fixture", Signature: hex.EncodeToString(signed)})
	writeWorkspaceFile(t, root, "catalog.json", string(catalogBytes))
	writeWorkspaceFile(t, root, "signature.json", string(signature))
	request := func(mathVersion, offsetVersion string) {
		t.Helper()
		req := packagesource.RegistryRequests{Schema: packagesource.RegistryRequestsSchema, Packages: []packagesource.RegistryRequest{
			{Path: unchanged.Path, PackageUID: unchanged.PackageUID, Version: offsetVersion},
			{Path: old.Path, PackageUID: old.PackageUID, Version: mathVersion},
		}}
		writeWorkspaceFile(t, root, "requests.json", string(preparationJSON(t, req)))
	}
	args := []string{"experimental", "registry-update-review", "trust.json", "catalog.json", "signature.json", "requests.json"}
	fail := func(args []string, status int, text string) {
		t.Helper()
		if got := run(args...); got.status != status || got.stdout != "" || !strings.Contains(got.stderr, text) {
			t.Fatalf("expected %s: %+v", text, got)
		}
	}
	request(next.Version, unchanged.Version)
	fail(args, ExitPackageFailure, "offline source cache miss")
	nextArchive := packagesource.CachePath + "/" + next.SHA256 + ".zip"
	writeWorkspaceFile(t, root, nextArchive, string(source))
	before[nextArchive] = source
	success := run(args...)
	if success.status != ExitSuccess || success.stderr != "" {
		t.Fatalf("review: %+v", success)
	}
	requirePublicCLIObservation(t, run(args...), success)
	writeWorkspaceFile(t, root, "--batch", string(preparationJSON(t, trust)))
	legacyTrustPath := slices.Clone(args)
	legacyTrustPath[2] = "--batch"
	requirePublicCLIObservation(t, run(legacyTrustPath...), success)
	writeWorkspaceFile(t, root, "vendor/offset/extra.txt", "local file outside the locked source digest")
	fail(args, ExitPackageFailure, "unchanged source differs")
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
	writeWorkspaceFile(t, replay, offsetArchive, string(before[offsetArchive]))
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
	request("^1.0.0", unchanged.Version)
	fail(args, ExitPackageFailure, "exact requested version")
	request(bad.Version, unchanged.Version)
	badArchive := packagesource.CachePath + "/" + bad.SHA256 + ".zip"
	writeWorkspaceFile(t, root, badArchive, string(incompatible))
	before[badArchive] = incompatible
	fail(args, ExitSourceDiagnostics, "E0101")

	batchArgs := slices.Insert(slices.Clone(args), 2, "--batch")
	request(next.Version, unchanged.Version)
	fail(batchArgs, ExitPackageFailure, "at least two direct dependency version changes")
	request(next.Version, nextOffset.Version)
	fail(args, ExitPackageFailure, "one direct dependency version change")
	fail(batchArgs, ExitPackageFailure, "vendor/offset: offline source cache miss")
	nextOffsetArchive := packagesource.CachePath + "/" + nextOffset.SHA256 + ".zip"
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(nextOffsetArchive))); !os.IsNotExist(err) {
		t.Fatalf("batch review wrote a missing cache entry: %v", err)
	}
	writeWorkspaceFile(t, root, nextOffsetArchive, string(nextOffsetSource))
	before[nextOffsetArchive] = nextOffsetSource
	batch := run(batchArgs...)
	if batch.status != ExitSuccess || batch.stderr != "" {
		t.Fatalf("batch review: %+v", batch)
	}
	requirePublicCLIObservation(t, run(batchArgs...), batch)
	policyArgs := slices.Insert(slices.Clone(batchArgs), 3, "--deny-new-effects")
	var approved registryBatchUpdateReview
	result := run(policyArgs...)
	if err := json.Unmarshal([]byte(result.stdout), &approved); err != nil || result.status != ExitSuccess || approved.Effects == nil || approved.Effects.Decision != "pass" || len(approved.Effects.Added) != 0 {
		t.Fatalf("batch approval: %v %v", result.stderr, err)
	}
	var batchReview registryBatchUpdateReview
	if err := json.Unmarshal([]byte(batch.stdout), &batchReview); err != nil {
		t.Fatal(err)
	}
	wantChanges := []registryManifestChange{
		{"math", old.Path, old.Version, next.Version}, {"offset", unchanged.Path, unchanged.Version, nextOffset.Version},
	}
	if batchReview.Schema != "fairyc.registry-update-batch-review/v1" || !slices.Equal(batchReview.Manifest, wantChanges) ||
		len(batchReview.Proposal.Changes) != 2 || batchReview.Lock.BeforeSHA256 != review.Lock.BeforeSHA256 ||
		!strings.HasSuffix(batchReview.Check, "lock verified") {
		t.Fatalf("unexpected batch review: %+v", batchReview)
	}
	originalDoc, err := lockfile.Parse(batchReview.Lock.Before)
	if err != nil {
		t.Fatal(err)
	}
	batchDoc, err := lockfile.Parse(batchReview.Lock.After)
	if err != nil {
		t.Fatal(err)
	}
	batchLock, err := lockfile.Marshal(batchDoc)
	if err != nil {
		t.Fatal(err)
	}
	if batchReview.Lock.AfterSHA256 != fmt.Sprintf("%x", sha256.Sum256(batchLock)) {
		t.Fatal("batch lock differs from the reported file digest")
	}
	diff := batchReview.LockDiff
	requireLockChanges := func(doc, other lockfile.Document, packages []string, edges []lockfile.DependencyRecord, version string) {
		t.Helper()
		var expectedPackages []string
		for _, want := range wantChanges {
			for _, pkg := range doc.Packages {
				if pkg.LocalPath == want.Path && pkg.Version == version {
					expectedPackages = append(expectedPackages, pkg.ID)
					if !slices.Contains(edges, lockfile.DependencyRecord{Owner: doc.Root, Binding: want.Binding, Target: pkg.ID}) {
						t.Fatalf("lock diff lacks updated edge for %s: %+v", want.Binding, edges)
					}
				}
			}
		}
		if len(expectedPackages) != len(wantChanges) {
			t.Fatalf("lock does not contain the two dependency pins at %s", version)
		}
		if doc.Root != other.Root {
			expectedPackages = append(expectedPackages, doc.Root)
		}
		slices.Sort(expectedPackages)
		if !slices.Equal(packages, expectedPackages) {
			t.Fatalf("lock package diff = %v, want %v", packages, expectedPackages)
		}
		var expectedEdges []lockfile.DependencyRecord
		for _, edge := range doc.Dependencies {
			if !slices.Contains(other.Dependencies, edge) {
				expectedEdges = append(expectedEdges, edge)
			}
		}
		if !slices.Equal(edges, expectedEdges) {
			t.Fatalf("lock dependency diff = %+v, want %+v", edges, expectedEdges)
		}
	}
	requireLockChanges(batchDoc, originalDoc, diff.AddedPackages, diff.AddedDependencies, next.Version)
	requireLockChanges(originalDoc, batchDoc, diff.RemovedPackages, diff.RemovedDependencies, old.Version)
	t.Run("offline bundle", func(t *testing.T) {
		proveRegistryReviewTransfer(t, runAt, root, before, trust, batch, compiler != "")
	})
	t.Run("native offline bundle", func(t *testing.T) {
		proveNativeRegistryReviewTransfer(t, runAt, root, before, compiler)
	})
	t.Run("unresolved policy", func(t *testing.T) {
		original := string(before["src/main.fy"])
		defer func() {
			writeWorkspaceFile(t, root, "src/main.fy", original)
			writeWorkspaceFile(t, root, lockfile.FileName, string(before[lockfile.FileName]))
		}()
		for reason, extra := range map[string]string{
			"external-ffi":          "unsafe extern C fn i32 probe(); fn i32 bridge() { return unsafe { probe() }; }",
			"indirect-closure-call": "fn i32 apply(fn i32(i32) action) { return action(2); } fn i32 bridge() { let fn i32(i32) f = fn [] i32(i32 x) { return x; }; return apply(f); }",
		} {
			writeWorkspaceFile(t, root, "src/main.fy", original+"\n"+extra+"\n")
			if got := run("check"); got.status != ExitSuccess {
				t.Fatal(got.stderr)
			}
			requirePublicCLIObservation(t, run("lock"), publicCLIObservation{stdout: "lock updated\n"})
			got := run(policyArgs...)
			if got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, "after:"+reason) {
				t.Fatalf("%s: %d %s", reason, got.status, got.stderr)
			}
		}
	})
	badOffsetArchive := packagesource.CachePath + "/" + badOffset.SHA256 + ".zip"
	writeWorkspaceFile(t, root, badOffsetArchive, string(badOffsetSource))
	before[badOffsetArchive] = badOffsetSource
	request(next.Version, badOffset.Version)
	fail(batchArgs, ExitSourceDiagnostics, "E0101")
	request(next.Version, unchanged.Version)
	writeWorkspaceFile(t, root, "catalog.json", string(catalogBytes)+" ")
	fail(args, ExitPackageFailure, "signature")
	for name, data := range before {
		if !bytes.Equal(readSourceFixture(t, root, name), data) {
			t.Fatalf("registry review changed %s", name)
		}
	}
	if got := run("check", "--locked"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("original lock after review: %+v", got)
	}
}

func proveRegistryReviewTransfer(t *testing.T, runAt func(string, ...string) publicCLIObservation, root string, before map[string][]byte, trust packagesource.RegistryTrust, batch publicCLIObservation, installed bool) {
	t.Helper()
	const output = "build/review.zip"
	export := []string{"experimental", "registry-update-review-export", "trust.json", "catalog.json", "signature.json", "requests.json", output}
	result := runAt(root, export...)
	if result.status != ExitSuccess || result.stderr != "" {
		t.Fatalf("export: %+v", result)
	}
	var receipt registryReviewExportReceipt
	if err := json.Unmarshal([]byte(result.stdout), &receipt); err != nil {
		t.Fatal(err)
	}
	data := readSourceFixture(t, root, output)
	if receipt.Schema != "fairyc.registry-review-export/v1" || receipt.Path != output ||
		receipt.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatalf("export receipt: %+v", receipt)
	}
	if got := runAt(root, export...); got.status != ExitPackageFailure || got.stdout != "" ||
		!bytes.Equal(readSourceFixture(t, root, output), data) {
		t.Fatalf("export should preserve existing bundle: %+v", got)
	}
	secondExport := slices.Clone(export)
	secondExport[len(secondExport)-1] = "build/second.zip"
	if got := runAt(root, secondExport...); got.status != ExitSuccess || got.stderr != "" ||
		!bytes.Equal(readSourceFixture(t, root, "build/second.zip"), data) {
		t.Fatalf("export should be reproducible: %+v", got)
	}
	destination := t.TempDir()
	for name, contents := range before {
		if !strings.HasPrefix(name, packagesource.CachePath+"/") {
			writeWorkspaceFile(t, destination, name, string(contents))
		}
	}
	const input = "incoming/review.zip"
	trustBytes := preparationJSON(t, trust)
	writeWorkspaceFile(t, destination, input, string(data))
	writeWorkspaceFile(t, destination, "trust.json", string(trustBytes))
	replay := []string{"experimental", "registry-update-review-replay", "trust.json", input, receipt.SHA256}
	requirePublicCLIObservation(t, runAt(destination, replay...), batch)
	t.Run("host profiles do not change signed review", func(t *testing.T) {
		raw := readSourceFixture(t, destination, lockfile.FileName)
		defer writeWorkspaceFile(t, destination, lockfile.FileName, string(raw))
		doc, err := lockfile.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		doc.Native = map[string]string{"x86_64-linux-gnu/development": strings.Repeat("a", 64)}
		prepared, err := lockfile.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		writeWorkspaceFile(t, destination, lockfile.FileName, string(prepared))
		requirePublicCLIObservation(t, runAt(destination, replay...), batch)
		if !bytes.Equal(prepared, readSourceFixture(t, destination, lockfile.FileName)) {
			t.Fatal("replay changed local profiles")
		}
	})
	var baselineEvidence registryReviewEvidence
	bundle, err := packagesource.ParseReviewBundle(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bundle.Report, &baselineEvidence); err != nil || baselineEvidence.Schema != registryReviewBundleSchema {
		t.Fatalf("pure Fairy export should retain v1 evidence: %q, %v", baselineEvidence.Schema, err)
	}
	requireStableReviewReplay(t, runAt(destination, "review-bundle", "replay", "trust.json", input, receipt.SHA256), receipt, baselineEvidence, "")

	failReplay := func(digest, message string) {
		t.Helper()
		args := slices.Clone(replay)
		args[len(args)-1] = digest
		got := runAt(destination, args...)
		if got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, message) {
			t.Fatalf("replay error should contain %q: %+v", message, got)
		}
	}
	untrusted := trust
	untrusted.MinimumSequence++
	writeWorkspaceFile(t, destination, "trust.json", string(preparationJSON(t, untrusted)))
	failReplay(receipt.SHA256, "rollback floor")
	writeWorkspaceFile(t, destination, "trust.json", string(trustBytes))
	for _, name := range []string{packagesource.FileName, lockfile.FileName} {
		writeWorkspaceFile(t, destination, name, string(before[name])+"\n")
		failReplay(receipt.SHA256, "baseline differs")
		writeWorkspaceFile(t, destination, name, string(before[name]))
	}
	mutated := slices.Clone(data)
	mutated[len(mutated)/2] ^= 1
	writeWorkspaceFile(t, destination, input, string(mutated))
	failReplay(receipt.SHA256, "SHA-256 does not match")

	writeBundle := func(contents packagesource.ReviewBundle) string {
		t.Helper()
		encoded, err := packagesource.MarshalReviewBundle(t.Context(), contents)
		if err != nil {
			t.Fatal(err)
		}
		writeWorkspaceFile(t, destination, input, string(encoded))
		return fmt.Sprintf("%x", sha256.Sum256(encoded))
	}
	badSources := bundle
	badSources.Sources = []byte("invalid source bundle")
	failReplay(writeBundle(badSources), "not a valid zip file")
	evidence := baselineEvidence
	evidence.Review.Check += " changed"
	bundle.Report = preparationJSON(t, evidence)
	badDigest := writeBundle(bundle)
	failReplay(badDigest, "differs from the reproduced review")
	writeWorkspaceFile(t, destination, input, string(data))
	requirePublicCLIObservation(t, runAt(destination, replay...), batch)

	if _, err := os.Lstat(filepath.Join(destination, filepath.FromSlash(packagesource.CachePath))); !os.IsNotExist(err) {
		t.Fatalf("replay created a cache: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(destination, "build")); !os.IsNotExist(err) {
		t.Fatalf("replay wrote a build directory: %v", err)
	}
	t.Run("buildable workspace", func(t *testing.T) {
		if runtime.GOARCH != "amd64" || runtime.GOOS != "windows" && runtime.GOOS != "linux" {
			t.Skip("reviewed workspace publication requires native Windows or Linux AMD64")
		}
		publish := append(slices.Clone(replay), "--workspace", "build/reviewed")
		candidate := filepath.Join(destination, "build", "reviewed")
		writeBundle(bundle)
		badReplay := slices.Clone(publish)
		badReplay[len(replay)-1] = badDigest
		if got := runAt(destination, badReplay...); got.status != ExitPackageFailure ||
			got.stdout != "" || !strings.Contains(got.stderr, "differs from the reproduced review") {
			t.Fatalf("unmatched review workspace: %+v", got)
		}
		if entries, err := os.ReadDir(filepath.Dir(candidate)); err != nil || len(entries) != 0 {
			t.Fatalf("failed replay left a stage or candidate: %v, %v", entries, err)
		}
		writeWorkspaceFile(t, destination, input, string(data))
		writeWorkspaceFile(t, destination, "unrelated.txt", "not part of the review")
		writeWorkspaceFile(t, destination, "fairy.linux.json", `{}`)
		if got := runAt(destination, publish...); got.status != ExitPackageFailure || !strings.Contains(got.stderr, "native project inputs") {
			t.Fatalf("native configuration was silently dropped: %+v", got)
		}
		if err := os.Remove(filepath.Join(destination, "fairy.linux.json")); err != nil {
			t.Fatal(err)
		}
		if !installed {
			requireCanceledPackageCommand(t, destination, "build/canceled-review", "review-bundle", "replay", "trust.json", input, receipt.SHA256, "--workspace", "build/canceled-review", "--build", "--release")
			requireCanceledPackageCommand(t, root, "build/canceled.zip", "review-bundle", "export", "trust.json", "catalog.json", "signature.json", "requests.json", "build/canceled.zip")
			const retained = "build/retained-review"
			requireRetainedPublication(t, destination, retained, "review-bundle", "replay", "trust.json", input, receipt.SHA256, "--workspace", retained)
			if fmt.Sprintf("%x", sha256.Sum256(readSourceFixture(t, destination, retained+"/fairy.lock"))) != baselineEvidence.Review.Lock.AfterSHA256 {
				t.Fatal("retained review lock mismatch")
			}
			if runtime.GOOS == "linux" {
				const built = "build/retained-build"
				requireRetainedPublication(t, destination, built, "review-bundle", "replay", "trust.json", input, receipt.SHA256, "--workspace", built, "--build")
				digest := fmt.Sprintf("%x", sha256.Sum256(readSourceFixture(t, destination, built+"/"+registryReviewBuildPath)))
				requireCanceledPackageCommand(t, destination, "build/canceled-handoff.zip", "review-bundle", "pack-build", input, digest, "build/canceled-handoff.zip", "--workspace", built)
				const handoff = "build/retained-handoff.zip"
				requireRetainedPublication(t, destination, handoff, "review-bundle", "pack-build", input, digest, handoff, "--workspace", built)
				if got := runAt(destination, "review-bundle", "verify-handoff", handoff, digest); got.status != ExitSuccess {
					t.Fatal(got.stderr)
				}
			}
			lost := slices.Clone(export)
			lost[len(lost)-1] = "build/retained-review.zip"
			requireRetainedPublication(t, root, lost[len(lost)-1], lost...)
		}
		guarded := runAt(destination, "review-bundle", "replay", "trust.json", input, receipt.SHA256, "--workspace", "build/approved", "--deny-new-effects")
		var published registryReviewReplayReceipt
		if err := json.Unmarshal([]byte(guarded.stdout), &published); err != nil || guarded.status != ExitSuccess || published.Result != "published" || published.Effects == nil || published.Effects.Decision != "pass" {
			t.Fatalf("guarded publication: %s %v", guarded.stderr, err)
		}
		if fmt.Sprintf("%x", sha256.Sum256(readSourceFixture(t, destination, "build/approved/fairy.lock"))) != baselineEvidence.Review.Lock.AfterSHA256 {
			t.Fatal("approved lock changed")
		}
		requirePublicCLIObservation(t, runAt(destination, publish...), batch)
		var review registryBatchUpdateReview
		if err := json.Unmarshal([]byte(batch.stdout), &review); err != nil {
			t.Fatal(err)
		}
		lock := readSourceFixture(t, candidate, lockfile.FileName)
		if fmt.Sprintf("%x", sha256.Sum256(lock)) != review.Lock.AfterSHA256 {
			t.Fatal("candidate did not retain the reviewed lock")
		}
		for _, name := range []string{"trust.json", "unrelated.txt", input, packagesource.ReviewBundleSources} {
			if _, err := os.Lstat(filepath.Join(candidate, filepath.FromSlash(name))); !os.IsNotExist(err) {
				t.Fatalf("published unreviewed file %s: %v", name, err)
			}
		}
		for _, name := range []string{"src/main.fy", "libs/local/fairy.toml", "libs/local/nested/src/local.fy"} {
			if !bytes.Equal(readSourceFixture(t, candidate, name), before[name]) {
				t.Fatalf("candidate changed checked local file %s", name)
			}
		}
		if got := runAt(destination, publish...); got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, "already exists") {
			t.Fatalf("existing candidate was not refused: %+v", got)
		}
		// Move the installed packages aside so successful fetch proves the
		// candidate contains usable cached archives, with no network fallback.
		if err := os.Rename(filepath.Join(candidate, "vendor"), filepath.Join(candidate, "saved-vendor")); err != nil {
			t.Fatal(err)
		}
		requirePublicCLIObservation(t, runAt(candidate, "fetch", "--locked", "--offline"), publicCLIObservation{
			stdout: "packages fetched: 2 package(s), 0 downloaded, 2 cache hit(s), 2 installed, 0 reused\n",
		})
		if installed {
			if !bytes.Equal(readSourceFixture(t, candidate, lockfile.FileName), lock) {
				t.Fatal("offline fetch modified the reviewed lock")
			}
			if runtime.GOOS == "windows" {
				// The reviewed source lock alone must not authorize a native build.
				releaseNativeArgs(t, runAt, candidate, "build")
			}
			lock = prepareReviewedBuild(t, runAt, candidate, lock)
			if got := runAt(candidate, "build", "--locked"); got.status != ExitSuccess || got.stderr != "" {
				t.Fatalf("build candidate: %+v", got)
			}
			manifest, err := projectmanifest.Parse(readSourceFixture(t, candidate, projectmanifest.FileName))
			if err != nil {
				t.Fatal(err)
			}
			executable := filepath.Join(candidate, "build", manifest.Package.Name)
			if runtime.GOOS == "windows" {
				executable += ".exe"
			}
			requirePublicCLIObservation(t, observePublicCLI(t, candidate, executable), publicCLIObservation{status: 45})
			proveReviewBuildTransfer(t, runAt, destination, receipt, baselineEvidence, "")
		}
		if !bytes.Equal(readSourceFixture(t, candidate, lockfile.FileName), lock) {
			t.Fatal("offline fetch or build modified the reviewed lock")
		}
	})
	if _, err := os.Lstat(filepath.Join(destination, filepath.FromSlash(packagesource.CachePath))); !os.IsNotExist(err) {
		t.Fatalf("publication wrote a cache in the recipient workspace: %v", err)
	}
	for name, contents := range before {
		if !strings.HasPrefix(name, packagesource.CachePath+"/") && !bytes.Equal(readSourceFixture(t, destination, name), contents) {
			t.Fatalf("replay changed %s", name)
		}
	}
}

func requireCanceledPackageCommand(t *testing.T, root, output string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, diag bytes.Buffer
	if code := RunWithContext(ctx, args, root, strings.NewReader(""), &out, &diag); code != ExitPackageFailure || out.Len() != 0 || !strings.Contains(diag.String(), context.Canceled.Error()) {
		t.Fatalf("canceled %v: code %d stdout %q stderr %q", args, code, out.String(), diag.String())
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(output))); !os.IsNotExist(err) {
		t.Fatalf("unexpected publication %s: %v", output, err)
	}
}
