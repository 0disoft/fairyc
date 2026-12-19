package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"slices"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const (
	legacyReviewBuildSchema   = "fairyc.registry-review-build/v1"
	registryReviewBuildSchema = "fairyc.registry-review-build/v2"
	releaseReviewBuildSchema  = "fairyc.registry-review-build/v3"
	registryReviewBuildPath   = "build/review-build.json"
)

type registryReviewBuildReceipt struct {
	Schema              string                `json:"schema"`
	BundleSchema        string                `json:"bundleSchema"`
	BundleSHA256        string                `json:"bundleSha256"`
	BaselinePlanSHA256  string                `json:"baselineSourcePlanSha256"`
	CandidatePlanSHA256 string                `json:"candidateSourcePlanSha256"`
	BaselineLockSHA256  string                `json:"baselineLockSha256"`
	Build               workspaceBuildReceipt `json:"build"`
}

func (transfer registryReviewTransfer) buildReviewedWorkspace(ctx context.Context, stage *os.Root, candidate workspaceloader.Workspace, plan []byte, review registryBatchUpdateReview, stderr io.Writer) ([]byte, int, error) {
	compiled, code := compileReviewStage(ctx, stage, candidate, transfer.verifyNative, transfer.release, stderr)
	if code != ExitSuccess {
		return nil, code, nil
	}
	if compiled.inputs.LockSHA256 != review.Lock.AfterSHA256 {
		return nil, ExitSuccess, fmt.Errorf("candidate lock differs from the compiled lock")
	}
	native, err := loadRegistryReviewNativeInputs(ctx, stage, transfer.verifyNative)
	if err != nil {
		return nil, ExitSuccess, err
	}
	if !slices.Equal(nativeReviewEvidence(native), transfer.replay.NativeInputs) {
		return nil, ExitSuccess, fmt.Errorf("reviewed native inputs changed during build")
	}
	output := path.Join("build", compiled.rootPackageName+compiled.target.ExecutableSuffix)
	receipt := registryReviewBuildReceipt{
		Schema: registryReviewBuildSchema, BundleSchema: transfer.replay.Schema, BundleSHA256: transfer.bundleSHA256,
		BaselinePlanSHA256: transfer.replay.SourcePlanSHA256, CandidatePlanSHA256: fmt.Sprintf("%x", sha256.Sum256(plan)),
		BaselineLockSHA256: review.Lock.BeforeSHA256, Build: describeWorkspaceBuild(output, nativeProfileName(transfer.release), compiled),
	}
	if transfer.release {
		receipt.Schema = releaseReviewBuildSchema
	}
	if err := validateReviewedNativeInputs(receipt.Build.NativeInputs, transfer.replay.NativeInputs, transfer.verifyNative); err != nil {
		return nil, ExitSuccess, err
	}
	lockDigest, err := reviewedWorkspaceInputDigest(stage, receipt)
	if err != nil {
		return nil, ExitSuccess, err
	}
	if err := checkReviewedBuildCandidate(ctx, candidate, lockDigest, receipt); err != nil {
		return nil, ExitSuccess, err
	}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return nil, ExitSuccess, err
	}
	encoded = append(encoded, '\n')
	if len(encoded) > maxReviewBuildReceiptBytes {
		return nil, ExitSuccess, fmt.Errorf("reviewed build receipt exceeds its byte bound")
	}
	if err := publishBuildArtifactWithOptions(stage.Name(), output, compiled.artifact.Bytes, false, buildPublicationOptions{Context: ctx}); err != nil {
		return nil, ExitSuccess, err
	}
	if err := publishBuildArtifactWithOptions(stage.Name(), registryReviewBuildPath, encoded, false, buildPublicationOptions{Context: ctx, Mode: 0o600}); err != nil {
		return nil, ExitSuccess, err
	}
	return encoded, ExitSuccess, nil
}

func validateReviewedNativeInputs(inputs workspaceNativeInputs, reviewed []registryReviewNativeInput, verified bool) error {
	scope := "declared"
	if verified {
		scope = "verified-local"
	}
	if inputs.Scope != scope {
		return fmt.Errorf("build native input scope %q differs from reviewed scope %q", inputs.Scope, scope)
	}
	if inputs.Files == nil {
		return fmt.Errorf("build native input list is missing")
	}
	byPath := make(map[string]string, len(reviewed))
	for _, file := range reviewed {
		byPath[file.Path] = file.SHA256
	}
	for _, file := range inputs.Files {
		if digest, found := byPath[file.Path]; !found || digest != file.SHA256 {
			return fmt.Errorf("build native input %q differs from the review", file.Path)
		}
	}
	return nil
}

func reviewedWorkspaceInputDigest(root *os.Root, receipt registryReviewBuildReceipt) ([sha256.Size]byte, error) {
	var empty [sha256.Size]byte
	plan, err := readPackageReview(root, packagesource.FileName, packagesource.MaxPlanBytes)
	if err != nil {
		return empty, fmt.Errorf("read candidate source plan: %w", err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(plan)) != receipt.CandidatePlanSHA256 {
		return empty, fmt.Errorf("candidate source plan SHA-256 differs from the review")
	}
	lock, err := readPackageReview(root, lockfile.FileName, lockfile.MaxBytes)
	if err != nil {
		return empty, fmt.Errorf("read candidate lock: %w", err)
	}
	digest := sha256.Sum256(lock)
	if fmt.Sprintf("%x", digest) != receipt.Build.LockSHA256 {
		return empty, fmt.Errorf("candidate lock SHA-256 differs from the build receipt")
	}
	return digest, nil
}

func checkReviewedBuildCandidate(ctx context.Context, candidate workspaceloader.Workspace, digest [sha256.Size]byte, receipt registryReviewBuildReceipt) error {
	inputs := verifiedWorkspaceBuildInputs(candidate, digest)
	if !sameReviewedSDK(inputs.SDK, receipt.Build.SDK) {
		return fmt.Errorf("candidate SDK differs from the build receipt")
	}
	match, err := workspaceloader.NewLockedFileSnapshot(candidate, digest).Matches(ctx, nil)
	if err != nil {
		return fmt.Errorf("recheck candidate workspace: %w", err)
	}
	if !match {
		return fmt.Errorf("reviewed workspace sources changed")
	}
	return nil
}

func sameReviewedSDK(a, b *workspaceBuildSDK) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// The stage already has a canonical source-only lock. Collect host evidence
// during the actual link, without updating the approved workspace or lock.
func compileReviewStage(ctx context.Context, stage *os.Root, candidate workspaceloader.Workspace, verified, release bool, stderr io.Writer) (compiledNativeWorkspace, int) {
	var result compiledNativeWorkspace
	options, err := stableNativeTargetOptions(ctx, stableNativeOptions{verifyNative: verified, release: release})
	if err != nil {
		return result, buildFailure(stderr, err)
	}
	if !cdriver.StableBuildPolicy(options.targetID, options.compilerName).ReviewEvidence {
		return result, buildFailure(stderr, fmt.Errorf("reviewed native evidence requires Linux AMD64 GCC or Windows AMD64 MSVC"))
	}
	doc, err := lockfile.FromWorkspace(candidate)
	if err != nil {
		return result, packageFailure(stderr, err)
	}
	data, err := lockfile.Marshal(doc)
	if err != nil {
		return result, packageFailure(stderr, err)
	}
	digest := sha256.Sum256(data)
	snapshot := workspaceloader.NewLockedFileSnapshot(candidate, digest)
	check := func() error {
		match, err := snapshot.Matches(ctx, nil)
		if err != nil {
			return err
		}
		if !match {
			return fmt.Errorf("reviewed workspace changed during build")
		}
		return nil
	}
	if err := check(); err != nil {
		return result, packageFailure(stderr, err)
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true, captureBuildInputs: true}
	lowered, code := lowerFromSnapshot(candidate, "verified", &digest, policy, string(options.targetID)+" workspace C-emission", stderr)
	if code != ExitSuccess {
		return result, code
	}
	options, err = loadWorkspaceNativeInputs(stage.Name(), options)
	if err != nil {
		return result, buildFailure(stderr, err)
	}
	options.control.Lock = new(cdriver.NativeLock)
	plan, code := prepareLoweredNative(lowered, options, policy, stderr)
	if code != ExitSuccess {
		return result, code
	}
	result.nativeCompilation, code = plan.compile(stderr)
	if code != ExitSuccess {
		return result, code
	}
	if err := check(); err != nil {
		return result, packageFailure(stderr, err)
	}
	if !reviewHandoffDigest(options.control.Lock.Digest) {
		return result, buildFailure(stderr, fmt.Errorf("missing reviewed native evidence"))
	}
	result.inputs = lowered.inputs
	result.rootPackageName = lowered.rootPackageName
	result.inputs.NativeInputs = describeWorkspaceNativeInputs(options)
	result.inputs.NativeSHA256 = options.control.Lock.Digest
	return result, ExitSuccess
}
