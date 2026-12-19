package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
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
		if runtime.GOOS == "windows" && (receipt.Build.Toolchain.Name != "msvc" || receipt.Build.Target != "x86_64-windows-msvc" || !strings.HasSuffix(receipt.Build.Artifact.Path, ".exe")) {
			t.Fatal(receipt.Build)
		}
		if !reviewHandoffDigest(receipt.Build.NativeSHA256) || receipt.Build.NativeSHA256 == receipt.Build.Artifact.SHA256 || receipt.Build.NativeSHA256 == receipt.Build.LockSHA256 {
			t.Fatal("missing independent native digest")
		}
		doc, raw, err := lockfile.Read(filepath.Join(workspace, lockfile.FileName))
		if err != nil || doc.Native != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != receipt.Build.LockSHA256 {
			t.Fatalf("reviewed lock changed: %v", err)
		}
		health := runAt(workspace, "doctor", "--workspace", "--json")
		var report workspaceHealth
		if health.status != 0 || json.Unmarshal([]byte(health.stdout), &report) != nil || report.Review != "local_match_untrusted" || report.SourceSHA256 != receipt.Build.LockSHA256 {
			t.Fatalf("review health: %+v", health)
		}
		bad := receipt
		bad.Build.NativeSHA256 = ""
		invalid := append(preparationJSON(t, bad), '\n')
		if _, err := decodeReviewedBuildReceipt(invalid, fmt.Sprintf("%x", sha256.Sum256(invalid))); err == nil {
			t.Fatal("missing native digest accepted")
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
		verified := publicCLIObservation{
			stdout: fmt.Sprintf("verified reviewed build: %s (%s)\nartifact SHA-256: %s\n",
				receipt.Build.Artifact.Path, receipt.Build.Target, receipt.Build.Artifact.SHA256),
		}
		requirePublicCLIObservation(t, verify(encoded), verified)
		// Recreate the historical wire format without the native digest.
		legacy := strings.Replace(string(encoded), registryReviewBuildSchema, legacyReviewBuildSchema, 1)
		legacy = strings.Replace(legacy, workspaceBuildReceiptSchema, "fairyc.workspace-build-receipt/v1", 1)
		legacy = strings.Replace(legacy, `"nativeSha256":"`+receipt.Build.NativeSHA256+`",`, "", 1)
		writeWorkspaceFile(t, copyRoot, registryReviewBuildPath, legacy)
		requirePublicCLIObservation(t, verify([]byte(legacy)), verified)
		writeWorkspaceFile(t, copyRoot, registryReviewBuildPath, string(encoded))
		proveReviewedBuildHandoff(t, runAt, producer, destination, receipt, nativeFile, verified)
		if bad := runAt(producer, append(replay, "--release")...); bad.status != ExitInvalidInvocation {
			t.Fatal(bad)
		}
		releaseDir := destination + "-release"
		result := runAt(producer, append(replay[:6:6], releaseDir, "--build", "--release")...)
		var optimized registryReviewBuildReceipt
		if result.status != 0 || json.Unmarshal([]byte(result.stdout), &optimized) != nil || optimized.Schema != releaseReviewBuildSchema || optimized.Build.Profile != "release" || optimized.Build.NativeSHA256 == receipt.Build.NativeSHA256 || optimized.Build.LockSHA256 != receipt.Build.LockSHA256 {
			t.Fatalf("release: %+v", result)
		}
		releaseRoot := filepath.Join(producer, filepath.FromSlash(releaseDir))
		if result.stderr != "" || string(readSourceFixture(t, releaseRoot, registryReviewBuildPath)) != result.stdout {
			t.Fatalf("release receipt differs from published bytes: %+v", result)
		}
		artifact := optimized.Build.Artifact
		image := readSourceFixture(t, releaseRoot, artifact.Path)
		imageHash := fmt.Sprintf("%x", sha256.Sum256(image))
		if len(image) == 0 || artifact.Path != receipt.Build.Artifact.Path || optimized.Build.Target != receipt.Build.Target || artifact.SHA256 != imageHash {
			t.Fatalf("release image does not match receipt: %+v", artifact)
		}
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(result.stdout)))
		releaseVerified := publicCLIObservation{stdout: fmt.Sprintf("verified reviewed build: %s (%s)\nartifact SHA-256: %s\n", artifact.Path, optimized.Build.Target, imageHash)}
		verifyRelease := func() publicCLIObservation {
			return runAt(producer, "review-bundle", "verify-build", nativeReviewInputPath, digest, "--workspace", releaseDir)
		}
		requirePublicCLIObservation(t, verifyRelease(), releaseVerified)
		proveReviewedBuildHandoff(t, runAt, producer, releaseDir, optimized, nativeFile, releaseVerified)
		for _, mismatch := range []string{strings.Replace(result.stdout, releaseReviewBuildSchema, registryReviewBuildSchema, 1), strings.Replace(result.stdout, `"profile":"release"`, `"profile":"development"`, 1)} {
			if _, err := decodeReviewedBuildReceipt([]byte(mismatch), fmt.Sprintf("%x", sha256.Sum256([]byte(mismatch)))); err == nil {
				t.Fatal("accepted mismatched release schema/profile")
			}
		}
		status := 45
		if evidence.Schema != registryReviewBundleSchema {
			status = 50
		}
		releaseExecutable := filepath.Join(releaseRoot, filepath.FromSlash(artifact.Path))
		requirePublicCLIObservation(t, observePublicCLI(t, releaseRoot, releaseExecutable), publicCLIObservation{status: status})
		changed := bytes.Clone(image)
		changed[len(changed)-1] ^= 1
		if err := os.WriteFile(releaseExecutable, changed, 0700); err != nil {
			t.Fatal(err)
		}
		if got := verifyRelease(); got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, "build artifact SHA-256 differs") {
			t.Fatalf("modified release executable: %+v", got)
		}
		if err := os.WriteFile(releaseExecutable, image, 0700); err != nil {
			t.Fatal(err)
		}
		requirePublicCLIObservation(t, verifyRelease(), releaseVerified)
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

func proveReviewedBuildHandoff(t *testing.T, runAt func(string, ...string) publicCLIObservation, producer, destination string, receipt registryReviewBuildReceipt, nativeFile string, verified publicCLIObservation) {
	t.Helper()
	workspace := filepath.Join(producer, filepath.FromSlash(destination))
	receiptBytes := readSourceFixture(t, workspace, registryReviewBuildPath)
	review := readSourceFixture(t, producer, nativeReviewInputPath)
	output := "build/handoff-" + path.Base(receipt.BundleSchema) + ".zip"
	repeat := "build/handoff-repeat.zip"
	if receipt.Schema == releaseReviewBuildSchema {
		output = "build/optimized-" + path.Base(receipt.BundleSchema) + ".zip"
		repeat = "build/optimized-repeat.zip"
	}
	const incoming = "handoff.zip"
	digest := fmt.Sprintf("%x", sha256.Sum256(receiptBytes))
	ignored := []string{".git/config", ".env", "build/full-compiler.log"}
	for _, name := range ignored {
		writeWorkspaceFile(t, workspace, name, "this file did not take part in the reviewed build")
	}
	pack := func(name string) publicCLIObservation {
		return runAt(producer, "review-bundle", "pack-build", nativeReviewInputPath, digest, name, "--workspace", destination)
	}
	requirePublicCLIObservation(t, pack(output), publicCLIObservation{stdout: fmt.Sprintf("packed reviewed build: %s\nreceipt SHA-256: %s\n", output, digest)})
	encoded := readSourceFixture(t, producer, output)
	handoff, err := packagesource.ParseReviewBuildHandoff(t.Context(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(handoff.Review, review) || !bytes.Equal(handoff.Workspace[registryReviewBuildPath], receiptBytes) ||
		!bytes.Equal(handoff.Workspace[receipt.Build.Artifact.Path], readSourceFixture(t, workspace, receipt.Build.Artifact.Path)) {
		t.Fatal("handoff changed the review ZIP, receipt or executable")
	}
	for name := range handoff.Workspace {
		if slices.Contains(ignored, name) || strings.HasPrefix(name, packagesource.CachePath+"/") || strings.HasPrefix(name, "vendor/") {
			t.Fatalf("handoff copied unrelated or redundant input %q", name)
		}
	}
	recipient := t.TempDir()
	verify := func(trusted string) publicCLIObservation {
		return runAt(recipient, "review-bundle", "verify-handoff", incoming, trusted)
	}
	assertRecipient := func(archive []byte) {
		t.Helper()
		items, err := os.ReadDir(recipient)
		if err != nil || len(items) != 1 || items[0].Name() != incoming {
			t.Fatalf("verification changed the recipient directory: %v, %v", items, err)
		}
		if !bytes.Equal(readSourceFixture(t, recipient, incoming), archive) {
			t.Fatal("verification changed the incoming archive")
		}
	}
	writeWorkspaceFile(t, recipient, incoming, string(encoded))
	requirePublicCLIObservation(t, verify(digest), verified)
	assertRecipient(encoded)
	if receipt.BundleSchema != registryVerifiedReviewBundleSchema {
		return
	}

	requirePublicCLIObservation(t, pack(repeat), publicCLIObservation{stdout: fmt.Sprintf("packed reviewed build: %s\nreceipt SHA-256: %s\n", repeat, digest)})
	if !bytes.Equal(encoded, readSourceFixture(t, producer, repeat)) {
		t.Fatal("packing the same reviewed build changed the ZIP")
	}
	if got := pack(output); got.status != ExitPackageFailure || got.stdout != "" ||
		!bytes.Equal(encoded, readSourceFixture(t, producer, output)) {
		t.Fatalf("existing handoff was overwritten or accepted: %+v", got)
	}
	reject := func(trusted, want string) {
		t.Helper()
		got := verify(trusted)
		if got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, want) {
			t.Fatalf("expected %q while verifying handoff: %+v", want, got)
		}
	}
	reject(strings.Repeat("0", 64), "build receipt SHA-256")
	for _, omission := range []struct{ name, want string }{
		{registryReviewBuildPath, "handoff is missing its build receipt"},
		{receipt.Build.Artifact.Path, fmt.Sprintf("missing required handoff input %q", receipt.Build.Artifact.Path)},
	} {
		incomplete := handoff
		incomplete.Workspace = maps.Clone(handoff.Workspace)
		delete(incomplete.Workspace, omission.name)
		archive, err := packagesource.MarshalReviewBuildHandoff(t.Context(), incomplete)
		if err != nil {
			t.Fatal(err)
		}
		writeWorkspaceFile(t, recipient, incoming, string(archive))
		reject(digest, omission.want)
		assertRecipient(archive)
	}
	writeWorkspaceFile(t, recipient, incoming, string(encoded))
	requirePublicCLIObservation(t, verify(digest), verified)
	assertRecipient(encoded)

	for _, change := range []struct{ name, want string }{
		{packagesource.FileName, "candidate source plan SHA-256"},
		{lockfile.FileName, "candidate lock SHA-256"},
		{"src/main.fy", "candidate sources or SDK do not match the lock"},
		{nativeFile, "SHA-256 differs"},
		{receipt.Build.Artifact.Path, "build artifact SHA-256"},
		{".env", "unexpected handoff input"},
	} {
		original, found := handoff.Workspace[change.name]
		replacement := bytes.Clone(original)
		if found {
			replacement[len(replacement)-1] ^= 1
		} else {
			replacement = []byte("unapproved input")
		}
		handoff.Workspace[change.name] = replacement
		changed, err := packagesource.MarshalReviewBuildHandoff(t.Context(), handoff)
		if err != nil {
			t.Fatal(err)
		}
		writeWorkspaceFile(t, recipient, incoming, string(changed))
		reject(digest, change.want)
		if found {
			handoff.Workspace[change.name] = original
		} else {
			delete(handoff.Workspace, change.name)
		}
	}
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

func TestReviewedBuildMSVCTargetPairs(t *testing.T) {
	for _, schema := range []string{registryReviewBuildSchema, releaseReviewBuildSchema} {
		var receipt registryReviewBuildReceipt
		receipt.Schema = schema
		receipt.Build.Schema = workspaceBuildReceiptSchema
		receipt.Build.Profile = nativeProfileName(schema == releaseReviewBuildSchema)
		receipt.Build.NativeSHA256 = strings.Repeat("a", 64)
		for _, tc := range []struct {
			target, compiler string
			ok               bool
		}{
			{"x86_64-windows-msvc", "msvc", true}, {"x86_64-linux-gnu", "gcc", true},
			{"x86_64-windows-msvc", "gcc", false}, {"x86_64-linux-gnu", "msvc", false}, {"x86_64-windows-msvc", "", false},
		} {
			receipt.Build.Target = tc.target
			receipt.Build.Toolchain.Name = tc.compiler
			raw, err := json.Marshal(receipt)
			if err != nil {
				t.Fatal(err)
			}
			raw = append(raw, '\n')
			_, err = decodeReviewedBuildReceipt(raw, fmt.Sprintf("%x", sha256.Sum256(raw)))
			if (err == nil) != tc.ok {
				t.Fatalf("%s %+v: %v", schema, tc, err)
			}
		}
	}
}
