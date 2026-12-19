package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const maxReviewBuildReceiptBytes = 1 << 20

type reviewedBuildProof struct {
	receipt  registryReviewBuildReceipt
	evidence registryReviewEvidence
	bundle   packagesource.ReviewBundle
}

func runVerifyReviewedBuild(ctx context.Context, args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 4 || args[2] != "--workspace" ||
		!validSHA256Hex(args[1]) || strings.ToLower(args[1]) != args[1] ||
		(args[3] != "." && !packageReviewPath(args[3])) {
		return invocationError(stderr, "review-bundle verify-build requires a review ZIP, a lowercase receipt SHA-256 and --workspace <directory>")
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if err := ctx.Err(); err != nil {
		return packageFailure(stderr, err)
	}
	receipt, err := verifyReviewedBuild(ctx, sourceRoot, args[0], args[1], args[3])
	if err != nil {
		return packageFailure(stderr, fmt.Errorf("review build verification: %w", err))
	}
	return writeVerifiedReviewedBuild(stdout, stderr, receipt)
}

func writeVerifiedReviewedBuild(stdout, stderr io.Writer, receipt registryReviewBuildReceipt) int {
	if _, err := fmt.Fprintf(stdout, "verified reviewed build: %s (%s)\nartifact SHA-256: %s\n",
		receipt.Build.Artifact.Path, receipt.Build.Target, receipt.Build.Artifact.SHA256); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func verifyReviewedBuild(ctx context.Context, sourceRoot, bundlePath, expectedReceiptSHA256, workspacePath string) (registryReviewBuildReceipt, error) {
	root, err := os.OpenRoot(sourceRoot)
	if err != nil {
		return registryReviewBuildReceipt{}, err
	}
	defer root.Close()
	workspace, err := root.OpenRoot(filepath.FromSlash(workspacePath))
	if err != nil {
		return registryReviewBuildReceipt{}, fmt.Errorf("open reviewed workspace: %w", err)
	}
	defer workspace.Close()
	data, err := readPackageReview(workspace, registryReviewBuildPath, maxReviewBuildReceiptBytes)
	if err != nil {
		return registryReviewBuildReceipt{}, fmt.Errorf("read build receipt: %w", err)
	}
	receipt, err := decodeReviewedBuildReceipt(data, expectedReceiptSHA256)
	if err != nil {
		return registryReviewBuildReceipt{}, err
	}
	archive, err := readPackageReview(root, bundlePath, packagesource.MaxReviewBundleBytes)
	if err != nil {
		return registryReviewBuildReceipt{}, fmt.Errorf("read review ZIP: %w", err)
	}
	proof, err := bindReviewedBuild(receipt, archive)
	if err != nil {
		return registryReviewBuildReceipt{}, err
	}
	if err := proof.verifyFiles(ctx, workspace, nil); err != nil {
		return registryReviewBuildReceipt{}, err
	}
	return receipt, nil
}

func decodeReviewedBuildReceipt(data []byte, expectedReceiptSHA256 string) (registryReviewBuildReceipt, error) {
	if fmt.Sprintf("%x", sha256.Sum256(data)) != expectedReceiptSHA256 {
		return registryReviewBuildReceipt{}, fmt.Errorf("reviewed build receipt SHA-256 does not match")
	}
	var receipt registryReviewBuildReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return registryReviewBuildReceipt{}, fmt.Errorf("decode reviewed build receipt: %w", err)
	}
	if receipt.Build.Profile != nativeProfileName(receipt.Schema == releaseReviewBuildSchema) {
		return registryReviewBuildReceipt{}, fmt.Errorf("unsupported reviewed build target or profile")
	}
	var canonical []byte
	var err error
	switch {
	case (receipt.Schema == registryReviewBuildSchema || receipt.Schema == releaseReviewBuildSchema) && receipt.Build.Schema == workspaceBuildReceiptSchema:
		if !reviewHandoffDigest(receipt.Build.NativeSHA256) || receipt.Build.Toolchain.Name == "" || !cdriver.StableBuildPolicy(target.ID(receipt.Build.Target), receipt.Build.Toolchain.Name).ReviewEvidence {
			return registryReviewBuildReceipt{}, fmt.Errorf("invalid reviewed native evidence")
		}
		canonical, err = json.Marshal(receipt)
	case receipt.Schema == legacyReviewBuildSchema && receipt.Build.Schema == workspaceBuildReceiptSchema:
		canonical, err = json.Marshal(receipt)
	case receipt.Schema == legacyReviewBuildSchema && receipt.Build.Schema == "fairyc.workspace-build-receipt/v1":
		// V1 predates nativeSha256. Preserve its exact field order and byte checks.
		type historicalBuild struct {
			workspaceBuildReceipt
			OmitNative *string `json:"nativeSha256,omitempty"`
		}
		canonical, err = json.Marshal(struct {
			registryReviewBuildReceipt
			Original historicalBuild `json:"build"`
		}{receipt, historicalBuild{workspaceBuildReceipt: receipt.Build}})
	default:
		return registryReviewBuildReceipt{}, fmt.Errorf("unsupported reviewed build receipt schema")
	}
	if err != nil || !bytes.Equal(data, append(canonical, '\n')) {
		return registryReviewBuildReceipt{}, fmt.Errorf("reviewed build receipt is not canonical JSON")
	}
	return receipt, nil
}

func bindReviewedBuild(receipt registryReviewBuildReceipt, archive []byte) (reviewedBuildProof, error) {
	if fmt.Sprintf("%x", sha256.Sum256(archive)) != receipt.BundleSHA256 {
		return reviewedBuildProof{}, fmt.Errorf("review ZIP SHA-256 differs from the build receipt")
	}
	bundle, err := packagesource.ParseReviewBundle(archive)
	if err != nil {
		return reviewedBuildProof{}, err
	}
	var evidence registryReviewEvidence
	if err := json.Unmarshal(bundle.Report, &evidence); err != nil {
		return reviewedBuildProof{}, err
	}
	if err := checkReviewedBuildEvidence(receipt, evidence); err != nil {
		return reviewedBuildProof{}, err
	}
	return reviewedBuildProof{receipt: receipt, evidence: evidence, bundle: bundle}, nil
}

func checkReviewedBuildEvidence(receipt registryReviewBuildReceipt, evidence registryReviewEvidence) error {
	switch evidence.Schema {
	case registryReviewBundleSchema, registryNativeReviewBundleSchema, registryVerifiedReviewBundleSchema:
	default:
		return fmt.Errorf("unsupported review bundle schema")
	}
	if receipt.BundleSchema != evidence.Schema {
		return fmt.Errorf("review bundle schema differs from the build receipt")
	}
	if receipt.BaselinePlanSHA256 != evidence.SourcePlanSHA256 {
		return fmt.Errorf("baseline source plan SHA-256 differs from the review")
	}
	if receipt.BaselineLockSHA256 != evidence.Review.Lock.BeforeSHA256 {
		return fmt.Errorf("baseline lock SHA-256 differs from the review")
	}
	plan, err := json.Marshal(evidence.Review.Proposal.Resolution.SourcePlan)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(plan)) != receipt.CandidatePlanSHA256 {
		return fmt.Errorf("candidate source plan SHA-256 differs from the review")
	}
	if receipt.Build.LockSHA256 != evidence.Review.Lock.AfterSHA256 {
		return fmt.Errorf("candidate lock SHA-256 differs from the review")
	}
	return validateReviewedNativeInputs(receipt.Build.NativeInputs, evidence.NativeInputs, evidence.Schema == registryVerifiedReviewBundleSchema)
}

func (proof reviewedBuildProof) verifyFiles(ctx context.Context, workspace *os.Root, visit func(workspaceloader.Workspace, []registryReviewNativeFile) error) error {
	receipt, evidence := proof.receipt, proof.evidence
	build := receipt.Build
	targetID := target.ID(build.Target)
	nativeTarget, found := cdriver.LookupNativeTarget(targetID)
	if !found || build.Profile != nativeProfileName(receipt.Schema == releaseReviewBuildSchema) {
		return fmt.Errorf("unsupported reviewed build target or profile")
	}
	compilers := nativeTarget.Compilers
	if targetID == target.X8664WindowsMSVC {
		compilers = []string{"msvc"}
	}
	if build.Toolchain.Version == "" || !slices.Contains(compilers, build.Toolchain.Name) {
		return fmt.Errorf("build toolchain does not match target %q", build.Target)
	}
	digest, err := reviewedWorkspaceInputDigest(workspace, receipt)
	if err != nil {
		return err
	}
	raw, err := readPackageReview(workspace, lockfile.FileName, lockfile.MaxBytes)
	if err != nil {
		return err
	}
	if sha256.Sum256(raw) != digest {
		return fmt.Errorf("candidate lock changed during verification")
	}
	candidate, doc, err := loadReviewWorkspace(ctx, workspace.Name(), raw, receipt.Schema == legacyReviewBuildSchema)
	if err != nil {
		return fmt.Errorf("candidate sources or SDK do not match the lock: %w", err)
	}
	if receipt.Schema != legacyReviewBuildSchema && doc.Native != nil {
		return fmt.Errorf("reviewed source lock contains host native evidence")
	}
	if err := checkReviewedBuildCandidate(ctx, candidate, digest, receipt); err != nil {
		return err
	}
	verified := evidence.Schema == registryVerifiedReviewBundleSchema
	projectInputs, err := loadRegistryReviewNativeInputs(ctx, workspace, verified)
	if err != nil {
		return fmt.Errorf("read reviewed native inputs: %w", err)
	}
	if err := compareReviewBuildNativeFiles(nativeReviewEvidence(projectInputs), evidence.NativeInputs); err != nil {
		return err
	}
	options, err := loadWorkspaceNativeInputs(workspace.Name(), stableNativeOptions{release: receipt.Schema == releaseReviewBuildSchema, verifyNative: verified}.forNativeTarget(ctx, targetID, ""))
	if err != nil {
		return fmt.Errorf("read target native inputs: %w", err)
	}
	if err := compareReviewBuildNativeFiles(describeWorkspaceNativeInputs(options).Files, build.NativeInputs.Files); err != nil {
		return err
	}
	rootPackage, found := candidate.Package(".")
	if !found || build.Artifact.Path != path.Join("build", rootPackage.Manifest.Package.Name+nativeTarget.ExecutableSuffix) {
		return fmt.Errorf("artifact path does not match the locked package and target")
	}
	if err := verifyReviewedArtifact(workspace, build.Artifact); err != nil {
		return err
	}
	if visit != nil {
		return visit(candidate, projectInputs)
	}
	return nil
}

func compareReviewBuildNativeFiles(actual, expected []nativeInputDigest) error {
	for len(actual) != 0 && len(expected) != 0 {
		a, b := actual[0], expected[0]
		switch {
		case a.Path < b.Path:
			return fmt.Errorf("unexpected native input %q", a.Path)
		case b.Path < a.Path:
			return fmt.Errorf("missing native input %q", b.Path)
		case a.SHA256 != b.SHA256:
			return fmt.Errorf("native input %q SHA-256 differs", a.Path)
		}
		actual, expected = actual[1:], expected[1:]
	}
	if len(actual) != 0 {
		return fmt.Errorf("unexpected native input %q", actual[0].Path)
	}
	if len(expected) != 0 {
		return fmt.Errorf("missing native input %q", expected[0].Path)
	}
	return nil
}

func verifyReviewedArtifact(workspace *os.Root, artifact nativeInputDigest) error {
	file, info, err := durablefile.OpenRegularWithInfo(workspace, filepath.FromSlash(artifact.Path))
	if err != nil {
		return fmt.Errorf("open build artifact: %w", err)
	}
	defer file.Close()
	if info.Size() <= 0 || info.Size() > cdriver.MaxNativeArtifactBytes {
		return fmt.Errorf("build artifact size is outside the native image bounds")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, cdriver.MaxNativeArtifactBytes+1))
	if err != nil || n != info.Size() {
		return fmt.Errorf("build artifact changed or could not be read")
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != artifact.SHA256 {
		return fmt.Errorf("build artifact SHA-256 differs from the build receipt")
	}
	return nil
}
