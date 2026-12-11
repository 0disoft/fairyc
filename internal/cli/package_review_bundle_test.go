package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
)

const crossHostReviewReceiptPath = "incoming/receipt.json"

func TestStableReviewBundleInvocation(t *testing.T) {
	tests := []struct {
		args []string
		text string
	}{
		{nil, "review-bundle requires export, replay or verify-build"},
		{[]string{"import"}, "review-bundle requires export, replay or verify-build"},
		{[]string{"export", "trust.json"}, "review-bundle export requires"},
		{[]string{"replay", "trust.json", "incoming.zip", "bad"}, "requires a lowercase SHA-256 digest"},
		{[]string{"replay", "trust.json", "incoming.zip", strings.Repeat("0", 64), "--workspace", "build/../outside"}, "canonical relative path"},
		{[]string{"replay", "trust.json", "incoming.zip", strings.Repeat("0", 64), "--workspace", "build/review", "--effects"}, "--effects is read-only"},
		{[]string{"verify-build", "incoming.zip", "bad", "--workspace", "build/review"}, "verify-build requires a review ZIP, a lowercase receipt SHA-256 and --workspace <directory>"},
		{[]string{"pack-build", "incoming.zip", strings.Repeat("0", 64), "handoff.zip", "--workspace", "."}, "portable .zip path under build/"},
		{[]string{"pack-build", "incoming.zip", strings.Repeat("0", 64), "build/handoff.zip", "--workspace", "C:/review"}, "pack-build requires"},
		{[]string{"verify-handoff", "../handoff.zip", strings.Repeat("0", 64)}, "verify-handoff requires"},
		{[]string{"verify-handoff", "handoff.zip", strings.Repeat("A", 64)}, "verify-handoff requires"},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			code, out, stderr := runForTest(append([]string{"review-bundle"}, tc.args...), t.TempDir())
			if code != ExitInvalidInvocation || out != "" || !strings.Contains(stderr, tc.text) {
				t.Fatalf("invalid review-bundle invocation: %d %q %q", code, out, stderr)
			}
		})
	}
}

func requireStableReviewReplay(t *testing.T, got publicCLIObservation, exported registryReviewExportReceipt, evidence registryReviewEvidence, output string) {
	t.Helper()
	result := "verified"
	if output != "" {
		result = "published"
	}
	want := registryReviewReplayReceipt{
		Schema: "fairyc.registry-review-replay/v1", BundleSchema: evidence.Schema, BundleSHA256: exported.SHA256,
		Result: result, Workspace: output, Lock: evidence.Review.Lock, Check: evidence.Review.Check,
	}
	requirePublicCLIObservation(t, got, publicCLIObservation{stdout: string(preparationJSON(t, want)) + "\n"})
}

func proveStableNativeReviewTransfer(t *testing.T, runAt func(string, ...string) publicCLIObservation, sender, recipient string,
	archive []byte, receipt registryReviewExportReceipt, evidence registryReviewEvidence, compiler string,
) {
	t.Helper()
	const output = "build/stable-native-review.zip"
	stable := runAt(sender, "review-bundle", "export", "trust.json", "catalog.json", "signature.json", "requests.json", output)
	want := receipt
	want.Path = output
	requirePublicCLIObservation(t, stable, publicCLIObservation{stdout: string(preparationJSON(t, want)) + "\n"})
	if !bytes.Equal(readSourceFixture(t, sender, output), archive) {
		t.Fatal("stable export changed the review ZIP")
	}
	requireStableReviewReplay(t, runAt(recipient, "review-bundle", "replay", "trust.json", nativeReviewInputPath, receipt.SHA256), receipt, evidence, "")
	exchange := os.Getenv("FAIRYC_REVIEW_EXCHANGE_DIR")
	if compiler != "" && exchange != "" {
		copyCrossHostReview(t, exchange, runtime.GOOS, recipient, stable.stdout, false)
	}
}

func copyCrossHostReview(t *testing.T, exchange, host, recipient, receipt string, omitBuild bool) {
	t.Helper()
	target := filepath.Join(exchange, host)
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(recipient)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if omitBuild && entry.Name() == "build" {
			continue
		}
		if entry.IsDir() {
			if err := os.CopyFS(filepath.Join(target, entry.Name()), os.DirFS(filepath.Join(recipient, entry.Name()))); err != nil {
				t.Fatal(err)
			}
		} else {
			writeWorkspaceFile(t, target, entry.Name(), string(readSourceFixture(t, recipient, entry.Name())))
		}
	}
	writeWorkspaceFile(t, target, crossHostReviewReceiptPath, receipt)
}

func TestReleaseInstalledCrossHostReview(t *testing.T) {
	testReleaseInstalledCrossHostReview(t, "")
}

func TestReleaseInstalledCrossHostVerifiedReview(t *testing.T) {
	testReleaseInstalledCrossHostReview(t, "verified-")
}

func testReleaseInstalledCrossHostReview(t *testing.T, prefix string) {
	t.Helper()
	compiler, exchange := os.Getenv("FAIRYC_RELEASE_COMPILER"), os.Getenv("FAIRYC_REVIEW_EXCHANGE_DIR")
	if compiler == "" || exchange == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER and FAIRYC_REVIEW_EXCHANGE_DIR after exporting with both hosts")
	}
	peer := "windows"
	if runtime.GOOS == "windows" {
		peer = "linux"
	} else if runtime.GOOS != "linux" {
		t.Skip("review exchange requires Windows and Linux")
	}
	recipient := t.TempDir()
	if err := os.CopyFS(recipient, os.DirFS(filepath.Join(exchange, prefix+peer))); err != nil {
		t.Fatal(err)
	}
	var receipt registryReviewExportReceipt
	if err := json.Unmarshal(readSourceFixture(t, recipient, crossHostReviewReceiptPath), &receipt); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(readSourceFixture(t, recipient, nativeReviewInputPath)))
	if receipt.Schema != "fairyc.registry-review-export/v1" || receipt.SHA256 != digest {
		t.Fatalf("invalid %s export receipt: %+v", peer, receipt)
	}
	bundle, err := packagesource.ParseReviewBundle(readSourceFixture(t, recipient, nativeReviewInputPath))
	if err != nil {
		t.Fatal(err)
	}
	var evidence registryReviewEvidence
	if err := json.Unmarshal(bundle.Report, &evidence); err != nil {
		t.Fatal(err)
	}
	baseline := readSourceFixture(t, recipient, lockfile.FileName)
	cache := filepath.Join(recipient, filepath.FromSlash(packagesource.CachePath))
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("cross-host baseline should start with an empty cache: %v", err)
	}
	runAt := func(root string, args ...string) publicCLIObservation {
		return observePublicCLI(t, root, compiler, args...)
	}
	const output = "build/cross-host"
	result := runAt(recipient, "review-bundle", "replay", "trust.json", nativeReviewInputPath, receipt.SHA256, "--workspace", output)
	requireStableReviewReplay(t, result, receipt, evidence, output)
	var flags []string
	if prefix != "" {
		if evidence.Schema != registryVerifiedReviewBundleSchema {
			t.Fatalf("unexpected verified review schema: %s", evidence.Schema)
		}
		flags = append(flags, "--verify-native")
	}
	proveReviewedNativeBuild(t, runAt, filepath.Join(recipient, filepath.FromSlash(output)), evidence.Review.Lock.AfterSHA256, compiler, flags...)
	if !bytes.Equal(readSourceFixture(t, recipient, lockfile.FileName), baseline) {
		t.Fatal("cross-host replay changed the baseline lock")
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("cross-host replay created a cache in the baseline: %v", err)
	}
	t.Logf("%s export replayed, restored and built on %s", peer, runtime.GOOS)
}
