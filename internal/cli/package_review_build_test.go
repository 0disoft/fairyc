package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
)

func proveReviewBuildTransfer(t *testing.T, runAt func(string, ...string) publicCLIObservation, producer string, bundle registryReviewExportReceipt, evidence registryReviewEvidence, nativeFile string) {
	t.Helper()
	t.Run("reviewed build "+evidence.Schema, func(t *testing.T) {
		destination := "build/reviewed-executable-" + path.Base(evidence.Schema)
		workspace := filepath.Join(producer, filepath.FromSlash(destination))
		replay := []string{"review-bundle", "replay", "trust.json", nativeReviewInputPath, bundle.SHA256, "--workspace", destination}
		if got := runAt(producer, append(replay[:5:5], "--build")...); got.status != ExitInvalidInvocation || got.stdout != "" {
			t.Fatalf("accepted --build without a workspace: %+v", got)
		}
		got := runAt(producer, append(replay, "--build")...)
		if got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("build and publish the reviewed candidate: %+v", got)
		}
		encoded := readSourceFixture(t, workspace, registryReviewBuildPath)
		var receipt registryReviewBuildReceipt
		if err := json.Unmarshal(encoded, &receipt); err != nil || got.stdout != string(encoded) {
			t.Fatalf("the receipt on stdout differs from the published file: %v, %s", err, encoded)
		}
		if receipt.Schema != registryReviewBuildSchema || receipt.BundleSchema != evidence.Schema ||
			receipt.BundleSHA256 != bundle.SHA256 || receipt.BaselineLockSHA256 != evidence.Review.Lock.BeforeSHA256 ||
			receipt.Build.Schema != workspaceBuildReceiptSchema || receipt.Build.LockSHA256 != evidence.Review.Lock.AfterSHA256 {
			t.Fatalf("unexpected connection between review and build: %+v", receipt)
		}
		recipient := t.TempDir()
		copyRoot := filepath.Join(recipient, "reviewed")
		if err := os.CopyFS(copyRoot, os.DirFS(workspace)); err != nil {
			t.Fatal(err)
		}
		archive := readSourceFixture(t, producer, nativeReviewInputPath)
		writeWorkspaceFile(t, recipient, nativeReviewInputPath, string(archive))
		verify := func(data []byte) publicCLIObservation {
			return runAt(recipient, "review-bundle", "verify-build", nativeReviewInputPath, fmt.Sprintf("%x", sha256.Sum256(data)), "--workspace", "reviewed")
		}
		requirePublicCLIObservation(t, verify(encoded), publicCLIObservation{
			stdout: fmt.Sprintf("verified reviewed build: %s (%s)\nartifact SHA-256: %s\n",
				receipt.Build.Artifact.Path, receipt.Build.Target, receipt.Build.Artifact.SHA256),
		})
		status := 45
		if evidence.Schema != registryReviewBundleSchema {
			status = 50
		}
		executable := filepath.Join(copyRoot, filepath.FromSlash(receipt.Build.Artifact.Path))
		requirePublicCLIObservation(t, observePublicCLI(t, copyRoot, executable), publicCLIObservation{status: status})
		if nativeFile == "" {
			return
		}
		reject := func(trusted []byte, diagnostic string) {
			t.Helper()
			failure := verify(trusted)
			if failure.status != ExitPackageFailure || failure.stdout != "" || !strings.Contains(failure.stderr, diagnostic) {
				t.Fatalf("expected %q from reviewed build verification: %+v", diagnostic, failure)
			}
		}
		for _, check := range []struct {
			root, file, diagnostic string
		}{
			{recipient, nativeReviewInputPath, "review ZIP SHA-256"},
			{copyRoot, registryReviewBuildPath, "build receipt SHA-256"},
			{copyRoot, packagesource.FileName, "candidate source plan SHA-256"},
			{copyRoot, lockfile.FileName, "candidate lock SHA-256"},
			{copyRoot, "src/main.fy", "candidate sources or SDK do not match the lock"},
			{copyRoot, nativeFile, fmt.Sprintf("native input %q SHA-256 differs", nativeFile)},
			{copyRoot, receipt.Build.Artifact.Path, "build artifact SHA-256"},
		} {
			original := readSourceFixture(t, check.root, check.file)
			changed := bytes.Clone(original)
			changed[len(changed)-1] ^= 1
			writeWorkspaceFile(t, check.root, check.file, string(changed))
			reject(encoded, check.diagnostic)
			writeWorkspaceFile(t, check.root, check.file, string(original))
		}
		receipt.Build.SDK = &workspaceBuildSDK{Identity: "another-sdk"}
		changedReceipt, err := json.Marshal(receipt)
		if err != nil {
			t.Fatal(err)
		}
		changedReceipt = append(changedReceipt, '\n')
		writeWorkspaceFile(t, copyRoot, registryReviewBuildPath, string(changedReceipt))
		reject(changedReceipt, "candidate SDK differs")
	})
}

func proveReviewBuildFailure(t *testing.T, runAt func(string, ...string) publicCLIObservation, sender, recipient, nativeSource string) {
	t.Helper()
	t.Run("failed build publishes no workspace", func(t *testing.T) {
		const bridge = "native/bridge.c"
		const bundlePath = "build/compile-failure.zip"
		const replayPath = "incoming/compile-failure.zip"
		const destination = "build/compile-failure"
		for _, root := range []string{sender, recipient} {
			writeWorkspaceFile(t, root, bridge, nativeSource+"\n#error fairy_review_compile_failed\n")
			defer writeWorkspaceFile(t, root, bridge, nativeSource)
		}
		export := runAt(sender, "review-bundle", "export", "trust.json", "catalog.json", "signature.json", "requests.json", bundlePath)
		var receipt registryReviewExportReceipt
		if export.status != ExitSuccess || export.stderr != "" || json.Unmarshal([]byte(export.stdout), &receipt) != nil {
			t.Fatalf("export reviewed native inputs: %+v", export)
		}
		writeWorkspaceFile(t, recipient, replayPath, string(readSourceFixture(t, sender, bundlePath)))
		failure := runAt(recipient, "review-bundle", "replay", "trust.json", replayPath, receipt.SHA256, "--workspace", destination, "--build")
		if failure.status != ExitBuildFailure || failure.stdout != "" || !strings.Contains(failure.stderr, "fairy_review_compile_failed") {
			t.Fatalf("expected the C compiler to reject the reviewed inputs: %+v", failure)
		}
		if _, err := os.Lstat(filepath.Join(recipient, filepath.FromSlash(destination))); !os.IsNotExist(err) {
			t.Fatalf("failed build published a workspace: %v", err)
		}
	})
}
