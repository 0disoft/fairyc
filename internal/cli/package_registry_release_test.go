package cli

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/atlasmap"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
)

const (
	publishedReleaseUID = "example.publisher.math"
	publishedReleaseV1  = "module math; pub fn i32 value() { return 41; }\n"
	publishedReleaseV2  = "module math; @effects(console) pub fn i32 value() { return 42; }\n"
)

func TestRegistryPublishedReleaseOffline(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	var runAt packagePreparationInvoker = runForTest
	if compiler != "" {
		runAt = func(args []string, workspace string) (int, string, string) {
			got := observePublicCLI(t, workspace, compiler, args...)
			return got.status, got.stdout, got.stderr
		}
	}
	run := func(root string, args ...string) string {
		t.Helper()
		code, out, stderr := runAt(args, root)
		if code != ExitSuccess || stderr != "" {
			t.Fatalf("%v: %d, stdout=%q, stderr=%q", args, code, out, stderr)
		}
		return out
	}
	publisher := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", publisher}, args...)...)
		for _, entry := range os.Environ() {
			name, _, _ := strings.Cut(entry, "=")
			if !strings.HasPrefix(strings.ToUpper(name), "GIT_") {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture git %q: %v %s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "-q")
	git("config", "core.autocrlf", "false")
	git("config", "core.hooksPath", filepath.Join(publisher, ".git", "empty-hooks"))
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.invalid")
	commit := func(version, source string) string {
		t.Helper()
		writeWorkspaceFile(t, publisher, "fairy.toml", fmt.Sprintf(`schema="fairyc.manifest/v1"
[package]
uid=%q
name="math"
version=%q
language="fairyc-language/21"
source="src"
`, publishedReleaseUID, version))
		writeWorkspaceFile(t, publisher, "src/math.fy", source)
		git("add", "fairy.toml", "src/math.fy")
		git("commit", "-qm", version)
		return git("rev-parse", "HEAD")
	}
	oldCommit := commit("1.0.0", publishedReleaseV1)
	newCommit := commit("1.1.0", publishedReleaseV2)
	writeWorkspaceFile(t, publisher, "src/math.fy", "uncommitted contents\n")
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sender, recipient := t.TempDir(), t.TempDir()
	trust := preparationJSON(t, packagesource.RegistryTrust{Schema: packagesource.RegistryTrustSchema, MinimumSequence: 1,
		Keys: []packagesource.RegistryKey{{ID: "publisher", PublicKey: hex.EncodeToString(public)}}})
	expires := time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format(time.RFC3339)
	prepare := func(commit, version, sequence, output string) ([]string, registryReleaseReceipt) {
		t.Helper()
		args := []string{"experimental", "registry-prepare-release", publisher, commit, output,
			"--url", "https://packages.example/math-" + version + ".zip", "--sequence", sequence, "--expires", expires}
		var receipt registryReleaseReceipt
		out := run(sender, args...)
		if json.Unmarshal([]byte(out), &receipt) != nil || receipt.Schema != "fairyc.registry-release-kit/v1" ||
			receipt.Snapshot.Commit != commit || receipt.Snapshot.Version != version || receipt.Snapshot.PackageUID != publishedReleaseUID ||
			receipt.Path != output || receipt.SourceArchive != "archives/"+receipt.Snapshot.SHA256+".zip" {
			t.Fatalf("invalid release receipt: %s", out)
		}
		return args, receipt
	}
	requireCanceledPackageCommand(t, sender, "canceled.zip", "experimental", "git-snapshot", publisher, oldCommit, "canceled.zip")
	requireRetainedPublication(t, sender, "snapshot.zip", "experimental", "git-snapshot", publisher, oldCommit, "snapshot.zip")
	oldArgs, oldReceipt := prepare(oldCommit, "1.0.0", "1", "build/old.zip")
	canceled := slices.Clone(oldArgs)
	canceled[4] = "build/canceled.zip"
	requireCanceledPackageCommand(t, sender, canceled[4], canceled...)
	lostReceipt := slices.Clone(oldArgs)
	lostReceipt[4] = "build/retained.zip"
	requireRetainedPublication(t, sender, lostReceipt[4], lostReceipt...)
	if !bytes.Equal(readSourceFixture(t, sender, lostReceipt[4]), readSourceFixture(t, sender, oldReceipt.Path)) {
		t.Fatal("retained release changed")
	}
	newArgs, newReceipt := prepare(newCommit, "1.1.0", "2", "build/new.zip")
	_, repeated := prepare(newCommit, "1.1.0", "2", "build/repeat.zip")
	if repeated.SHA256 != newReceipt.SHA256 ||
		!bytes.Equal(readSourceFixture(t, sender, newReceipt.Path), readSourceFixture(t, sender, repeated.Path)) {
		t.Fatal("same committed release produced different ZIP bytes")
	}
	if code, out, _ := runAt(oldArgs, sender); code != ExitPackageFailure || out != "" {
		t.Fatalf("existing release output accepted: %d %q", code, out)
	}
	badArgs := slices.Clone(newArgs)
	badArgs[4], badArgs[6] = "build/bad.zip", "http://packages.example/math.zip"
	if code, out, _ := runAt(badArgs, sender); code != ExitPackageFailure || out != "" {
		t.Fatalf("unusable release URL accepted: %d %q", code, out)
	}
	if _, err := os.Lstat(filepath.Join(sender, "build", "bad.zip")); !os.IsNotExist(err) {
		t.Fatalf("failed release left output: %v", err)
	}
	supply := func(receipt registryReleaseReceipt) {
		t.Helper()
		data := readSourceFixture(t, sender, receipt.Path)
		if fmt.Sprintf("%x", sha256.Sum256(data)) != receipt.SHA256 {
			t.Fatal("wrong kit digest")
		}
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(reader.File) != 3 {
			t.Fatalf("invalid release kit: %v", err)
		}
		read := func(index int, name string) []byte {
			t.Helper()
			file := reader.File[index]
			if file.Name != name {
				t.Fatalf("kit entry %d = %q, want %q", index, file.Name, name)
			}
			body, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			contents, err := io.ReadAll(body)
			if err != nil {
				t.Fatal(err)
			}
			return contents
		}
		archive, catalog, signable := read(0, receipt.SourceArchive), read(1, "catalog.json"), read(2, "catalog-signing.bin")
		if fmt.Sprintf("%x", sha256.Sum256(archive)) != receipt.Snapshot.SHA256 ||
			fmt.Sprintf("%x", sha256.Sum256(catalog)) != receipt.CatalogSHA256 ||
			!bytes.Equal(signable, append([]byte(packagesource.RegistrySignatureDomain), catalog...)) {
			t.Fatal("kit archive, catalog or signing bytes differ")
		}
		request := packagesource.RegistryRequests{Schema: packagesource.RegistryRequestsSchema,
			Packages: []packagesource.RegistryRequest{{Path: "vendor/math", PackageUID: publishedReleaseUID, Version: receipt.Snapshot.Version}}}
		signature := packagesource.RegistrySignature{Schema: packagesource.RegistrySignatureSchema, KeyID: "publisher",
			Signature: hex.EncodeToString(ed25519.Sign(private, signable))}
		writeWorkspaceFile(t, sender, "trust.json", string(trust))
		writeWorkspaceFile(t, sender, "catalog.json", string(catalog))
		writeWorkspaceFile(t, sender, "signature.json", string(preparationJSON(t, signature)))
		writeWorkspaceFile(t, sender, "requests.json", string(preparationJSON(t, request)))
		writeWorkspaceFile(t, sender, packagesource.CachePath+"/"+receipt.Snapshot.SHA256+".zip", string(archive))
	}
	supply(oldReceipt)
	var resolution packagesource.RegistryResolution
	inputs := []string{"trust.json", "catalog.json", "signature.json", "requests.json"}
	if err := json.Unmarshal([]byte(run(sender, append([]string{"experimental", "registry-resolve"}, inputs...)...)), &resolution); err != nil ||
		len(resolution.SourcePlan.Packages) != 1 || resolution.SourcePlan.Packages[0].SHA256 != oldReceipt.Snapshot.SHA256 {
		t.Fatalf("could not resolve signed first release: %+v, %v", resolution, err)
	}
	writeWorkspaceFile(t, sender, packagesource.FileName, string(preparationJSON(t, resolution.SourcePlan)))
	writeWorkspaceFile(t, sender, "fairy.toml", `schema="fairyc.manifest/v1"
[package]
uid="example.consumer"
name="consumer"
version="1.0.0"
language="fairyc-language/21"
source="src"
[workspace]
members=["vendor/math"]
[dependencies.math]
path="vendor/math"
version="1.0.0"
features=[]
`)
	writeWorkspaceFile(t, sender, "src/main.fy", `module main;
import math as m;
import std::bytes as bytes;
@effects(console) fn i32 main() { assert(bytes::equal(b"published", b"published")); return m::value(); }
`)
	run(sender, "experimental", "fetch-packages", "--offline")
	run(sender, "check")
	run(sender, "lock")
	for _, name := range []string{"fairy.toml", "fairy.sources.json", "fairy.lock", "src/main.fy", "vendor/math/fairy.toml", "vendor/math/src/math.fy", "trust.json"} {
		writeWorkspaceFile(t, recipient, name, string(readSourceFixture(t, sender, name)))
	}
	supply(newReceipt)
	var local registryUpdateReview
	localArgs := append([]string{"experimental", "registry-update-review", "--effects"}, inputs...)
	if err := json.Unmarshal([]byte(run(sender, localArgs...)), &local); err != nil || local.Effects == nil || local.Effects.Decision != "deny" || !slices.Equal(local.Effects.Added, []string{"console"}) {
		t.Fatalf("local effects: %+v %v", local.Effects, err)
	}
	export := append(append([]string{"review-bundle", "export"}, inputs...), "build/review.zip")
	if code, out, stderr := runAt(export, sender); code != ExitPackageFailure || out != "" || !strings.Contains(stderr, "at least two") {
		t.Fatalf("batch export changed its cardinality: %d %q %q", code, out, stderr)
	}
	exported := run(sender, append(export, "--single")...)
	writeWorkspaceFile(t, recipient, nativeReviewInputPath, string(readSourceFixture(t, sender, "build/review.zip")))
	writeWorkspaceFile(t, recipient, crossHostReviewReceiptPath, exported)
	var receipt registryReviewExportReceipt
	if err := json.Unmarshal([]byte(exported), &receipt); err != nil {
		t.Fatal(err)
	}
	replay := []string{"review-bundle", "replay", "trust.json", nativeReviewInputPath, receipt.SHA256}
	var report registryReviewReplayReceipt
	raw := run(recipient, append(replay, "--effects")...)
	if err := json.Unmarshal([]byte(raw), &report); err != nil || report.Effects == nil ||
		!bytes.Equal(preparationJSON(t, report.Effects), preparationJSON(t, local.Effects)) ||
		!slices.ContainsFunc(report.Effects.After.Calls, func(call atlasmap.EffectReviewCall) bool {
			return call.Caller.Name == "main" && call.Callee.Module == "math" && call.Callee.Name == "value" && call.EndByte > call.StartByte
		}) {
		t.Fatalf("replayed effect comparison: %+v %v", report.Effects, err)
	}
	blocked := append(replay, "--workspace", "build/blocked", "--build", "--deny-new-effects")
	if code, out, msg := runAt(blocked, recipient); code != ExitPackageFailure || out != "" || !strings.Contains(msg, "added:console") {
		t.Fatalf("effect gate: %d %s %s", code, out, msg)
	}
	if _, err := os.Stat(filepath.Join(recipient, "build", "blocked")); !os.IsNotExist(err) {
		t.Fatal("rejected review published a workspace")
	}
	replayPublishedRelease(t, recipient, compiler, run)
	if exchange := os.Getenv("FAIRYC_REVIEW_EXCHANGE_DIR"); exchange != "" && compiler != "" {
		copyCrossHostReview(t, exchange, "single-"+runtime.GOOS, recipient, exported, true)
	}
}

func TestReleaseInstalledCrossHostSingleReview(t *testing.T) {
	compiler, exchange := os.Getenv("FAIRYC_RELEASE_COMPILER"), os.Getenv("FAIRYC_REVIEW_EXCHANGE_DIR")
	if compiler == "" || exchange == "" {
		t.Skip("set the compiler and exchange directory after exporting on both hosts")
	}
	peer := "windows"
	if runtime.GOOS == "windows" {
		peer = "linux"
	}
	recipient := t.TempDir()
	if err := os.CopyFS(recipient, os.DirFS(filepath.Join(exchange, "single-"+peer))); err != nil {
		t.Fatal(err)
	}
	replayPublishedRelease(t, recipient, compiler, func(root string, args ...string) string {
		t.Helper()
		got := observePublicCLI(t, root, compiler, args...)
		if got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("%v: %+v", args, got)
		}
		return got.stdout
	})
}

func replayPublishedRelease(t *testing.T, recipient, compiler string, run func(string, ...string) string) {
	t.Helper()
	cache := filepath.Join(recipient, filepath.FromSlash(packagesource.CachePath))
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("recipient started with a source cache: %v", err)
	}
	baseline := readSourceFixture(t, recipient, lockfile.FileName)
	var exported registryReviewExportReceipt
	if err := json.Unmarshal(readSourceFixture(t, recipient, crossHostReviewReceiptPath), &exported); err != nil ||
		exported.Schema != "fairyc.registry-review-export/v1" {
		t.Fatalf("invalid review export: %+v, %v", exported, err)
	}
	bundle, err := packagesource.ParseReviewBundle(readSourceFixture(t, recipient, nativeReviewInputPath))
	if err != nil {
		t.Fatal(err)
	}
	var evidence registryReviewEvidence
	if err := json.Unmarshal(bundle.Report, &evidence); err != nil || evidence.Review.Schema != registrySingleTransferReviewSchema ||
		len(evidence.Review.Manifest) != 1 || evidence.Review.Manifest[0].After != "1.1.0" {
		t.Fatalf("unexpected single-release report: %+v, %v", evidence.Review.Manifest, err)
	}
	const output = "build/reviewed"
	result := run(recipient, "review-bundle", "replay", "trust.json", nativeReviewInputPath, exported.SHA256, "--workspace", output)
	requireStableReviewReplay(t, publicCLIObservation{stdout: result}, exported, evidence, output)
	candidate := filepath.Join(recipient, filepath.FromSlash(output))
	if err := os.Rename(filepath.Join(candidate, "vendor", "math"), filepath.Join(candidate, "saved-math")); err != nil {
		t.Fatal(err)
	}
	if out := run(candidate, "fetch", "--locked", "--offline"); !strings.Contains(out, "0 downloaded, 1 cache hit(s), 1 installed") {
		t.Fatalf("package was not restored from the offline cache: %s", out)
	}
	lockBytes := readSourceFixture(t, candidate, lockfile.FileName)
	lock, err := lockfile.Parse(lockBytes)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(lockBytes)) != evidence.Review.Lock.AfterSHA256 {
		t.Fatalf("restored lock differs from approved lock: %v", err)
	}
	digest, err := packagecontent.Compute([]packagecontent.File{{Path: "math.fy", Bytes: []byte(publishedReleaseV2)}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(lock.Packages, func(record lockfile.PackageRecord) bool {
		return record.PackageUID == publishedReleaseUID && record.Version == "1.1.0" && record.SourceDigest == digest.String()
	}) || string(readSourceFixture(t, candidate, "vendor/math/src/math.fy")) != publishedReleaseV2 {
		t.Fatal("restored source differs from the committed release")
	}
	for _, test := range []struct{ root, expected string }{{recipient, ""}, {candidate, "console"}} {
		var effects atlasmap.EffectReview
		if err := json.Unmarshal([]byte(run(test.root, "experimental", "atlas-effects", "--package-uid", "example.consumer")), &effects); err != nil ||
			strings.Join(effects.ReachableEffects, ",") != test.expected {
			t.Fatalf("unexpected dependency effect review: %+v, %v", effects, err)
		}
	}
	oldSDK, err := lock.SDKPin()
	if err != nil || oldSDK == nil || oldSDK.Version != sdkstdlib.Version {
		t.Fatalf("unexpected restored SDK: %+v, %v", oldSDK, err)
	}
	// Language 21 must preserve the approved graph on a rejected historical pin.
	historical := []string{"experimental", "sdk-pin", sdkstdlib.ContractBaselineVersion}
	var rejected publicCLIObservation
	if compiler != "" {
		rejected = observePublicCLI(t, candidate, compiler, historical...)
	} else {
		rejected.status, rejected.stdout, rejected.stderr = runForTest(historical, candidate)
	}
	if rejected.status != ExitInvalidInvocation || rejected.stdout != "" || !strings.Contains(rejected.stderr, "language 21 requires SDK "+sdkstdlib.Version) || !bytes.Equal(lockBytes, readSourceFixture(t, candidate, lockfile.FileName)) {
		t.Fatalf("historical pin rejection did not preserve the reviewed lock: %+v", rejected)
	}
	var contract sdkContractReport
	if err := json.Unmarshal([]byte(run(candidate, "experimental", "sdk-contract", sdkstdlib.ContractBaselineVersion)), &contract); err != nil || contract.Version != sdkstdlib.ContractBaselineVersion || len(contract.Bundles) != 4 {
		t.Fatalf("historical contract inspection failed: %v", err)
	}
	run(candidate, "check", "--locked")
	if got := run(candidate, "experimental", "sdk-pin", sdkstdlib.Version); got != "SDK "+sdkstdlib.Version+": lock unchanged\n" || !bytes.Equal(lockBytes, readSourceFixture(t, candidate, lockfile.FileName)) {
		t.Fatalf("re-pin changed the reviewed lock: %s", got)
	}
	run(candidate, "check", "--locked")
	newLock, err := lockfile.Parse(readSourceFixture(t, candidate, lockfile.FileName))
	if err != nil {
		t.Fatal(err)
	}
	newSDK, err := newLock.SDKPin()
	if err != nil || newSDK == nil || newSDK.Version != sdkstdlib.Version || newSDK.Digest != oldSDK.Digest ||
		!slices.ContainsFunc(newLock.Packages, func(record lockfile.PackageRecord) bool {
			return record.PackageUID == publishedReleaseUID && record.Version == "1.1.0" && record.SourceDigest == digest.String()
		}) {
		t.Fatalf("SDK migration changed the restored package or SDK digest: %+v, %v", newSDK, err)
	}
	if compiler != "" {
		run(candidate, "lock", "--native")
		run(candidate, "build", "--locked")
		image := filepath.Join(candidate, "build", "consumer")
		if runtime.GOOS == "windows" {
			image += ".exe"
		}
		requirePublicCLIObservation(t, observePublicCLI(t, candidate, image), publicCLIObservation{status: 42})
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) || !bytes.Equal(baseline, readSourceFixture(t, recipient, lockfile.FileName)) {
		t.Fatal("approval changed the recipient baseline")
	}
	t.Logf("approved and restored %s 1.1.0 with source digest %s", publishedReleaseUID, digest)
}
