package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"path"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func runPackReviewedBuild(ctx context.Context, args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 5 || args[3] != "--workspace" || !reviewHandoffPath(args[0]) ||
		!reviewHandoffDigest(args[1]) || (args[4] != "." && !reviewHandoffPath(args[4])) {
		return invocationError(stderr, "review-bundle pack-build requires a review ZIP, a lowercase receipt SHA-256, an output ZIP and --workspace <directory>")
	}
	if _, err := validateBuildOutput(args[2]); err != nil || path.Ext(args[2]) != ".zip" {
		return invocationError(stderr, "review-bundle pack-build output must be a portable .zip path under build/")
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if err := ctx.Err(); err != nil {
		return packageFailure(stderr, err)
	}
	encoded, err := packReviewedBuild(ctx, sourceRoot, args[0], args[1], args[4])
	if err != nil {
		return packageFailure(stderr, fmt.Errorf("pack reviewed build: %w", err))
	}
	if err := publishBuildArtifactWithOptions(sourceRoot, args[2], encoded, false, buildPublicationOptions{Context: ctx, Mode: 0o600}); err != nil {
		return packageFailure(stderr, fmt.Errorf("publish build handoff: %w", err))
	}
	if _, err := fmt.Fprintf(stdout, "packed reviewed build: %s\nreceipt SHA-256: %s\n", args[2], args[1]); err != nil {
		return publishedOutputError(stderr, args[2], err)
	}
	return ExitSuccess
}

func runVerifyBuildHandoff(ctx context.Context, args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 2 || !reviewHandoffPath(args[0]) || !reviewHandoffDigest(args[1]) {
		return invocationError(stderr, "review-bundle verify-handoff requires a handoff ZIP and a lowercase receipt SHA-256")
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if err := ctx.Err(); err != nil {
		return packageFailure(stderr, err)
	}
	receipt, err := readAndVerifyBuildHandoff(ctx, sourceRoot, args[0], args[1])
	if err != nil {
		return packageFailure(stderr, fmt.Errorf("review build handoff verification: %w", err))
	}
	return writeVerifiedReviewedBuild(stdout, stderr, receipt)
}

func reviewHandoffPath(name string) bool {
	if len(name) > maxBuildPathBytes || !packageReviewPath(name) || name == "." {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if validatePortablePathComponent("review build handoff", part) != nil {
			return false
		}
	}
	return true
}

func reviewHandoffDigest(digest string) bool {
	return validSHA256Hex(digest) && strings.ToLower(digest) == digest
}

func packReviewedBuild(ctx context.Context, sourceRoot, reviewPath, expectedReceipt, workspacePath string) ([]byte, error) {
	root, err := os.OpenRoot(sourceRoot)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	workspace, err := root.OpenRoot(workspacePath)
	if err != nil {
		return nil, fmt.Errorf("open reviewed workspace: %w", err)
	}
	defer workspace.Close()
	receiptData, err := readPackageReview(workspace, registryReviewBuildPath, maxReviewBuildReceiptBytes)
	if err != nil {
		return nil, fmt.Errorf("read build receipt: %w", err)
	}
	receipt, err := decodeReviewedBuildReceipt(receiptData, expectedReceipt)
	if err != nil {
		return nil, err
	}
	archive, err := readPackageReview(root, reviewPath, packagesource.MaxReviewBundleBytes)
	if err != nil {
		return nil, fmt.Errorf("read review ZIP: %w", err)
	}
	proof, err := bindReviewedBuild(receipt, archive)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{registryReviewBuildPath: receiptData}
	err = proof.verifyFiles(ctx, workspace, func(candidate workspaceloader.Workspace, native []registryReviewNativeFile) error {
		return captureReviewedBuildHandoff(ctx, workspace, candidate, native, receipt, files)
	})
	if err != nil {
		return nil, err
	}
	handoff := packagesource.ReviewBuildHandoff{Review: archive, Workspace: files}
	encoded, err := packagesource.MarshalReviewBuildHandoff(ctx, handoff)
	if err != nil {
		return nil, err
	}
	// Check the exact captured inputs before publishing, including restoration of
	// the registry dependencies using only the original review's source archive.
	if err := proof.verifyHandoff(ctx, handoff.Workspace); err != nil {
		return nil, fmt.Errorf("verify captured build: %w", err)
	}
	return encoded, nil
}

func captureReviewedBuildHandoff(ctx context.Context, workspace *os.Root, candidate workspaceloader.Workspace, native []registryReviewNativeFile, receipt registryReviewBuildReceipt, files map[string][]byte) error {
	for _, file := range []struct {
		name  string
		limit int
	}{
		{packagesource.FileName, packagesource.MaxPlanBytes},
		{lockfile.FileName, lockfile.MaxBytes},
		{receipt.Build.Artifact.Path, cdriver.MaxNativeArtifactBytes},
	} {
		data, err := readPackageReview(workspace, file.name, file.limit)
		if err != nil {
			return fmt.Errorf("capture %q: %w", file.name, err)
		}
		files[file.name] = data
	}
	plan, err := packagesource.Parse(files[packagesource.FileName])
	if err != nil {
		return err
	}
	rootPackage, found := candidate.Package(".")
	if !found {
		return fmt.Errorf("reviewed workspace is missing its root package")
	}
	manifest, err := readReviewPackageManifest(workspace, rootPackage)
	if err != nil {
		return err
	}
	return visitReviewedHandoffInputs(ctx, workspace, candidate, plan, manifest, native, func(name string, contents []byte) error {
		if current, found := files[name]; found && !bytes.Equal(current, contents) {
			return fmt.Errorf("conflicting handoff inputs at %q", name)
		}
		files[name] = contents
		return nil
	})
}

func visitReviewedHandoffInputs(ctx context.Context, workspace *os.Root, candidate workspaceloader.Workspace, plan packagesource.Plan, manifest []byte, native []registryReviewNativeFile, visit func(string, []byte) error) error {
	if err := visitLocalReviewPackages(ctx, workspace, candidate, plan, manifest, visit); err != nil {
		return err
	}
	for _, file := range native {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := visit(file.evidence.Path, file.data); err != nil {
			return err
		}
	}
	return nil
}

func readAndVerifyBuildHandoff(ctx context.Context, sourceRoot, archivePath, expectedReceipt string) (registryReviewBuildReceipt, error) {
	root, err := os.OpenRoot(sourceRoot)
	if err != nil {
		return registryReviewBuildReceipt{}, err
	}
	defer root.Close()
	encoded, err := readPackageReview(root, archivePath, packagesource.MaxReviewBuildHandoffBytes)
	if err != nil {
		return registryReviewBuildReceipt{}, err
	}
	handoff, err := packagesource.ParseReviewBuildHandoff(ctx, encoded)
	if err != nil {
		return registryReviewBuildReceipt{}, err
	}
	receiptData := handoff.Workspace[registryReviewBuildPath]
	if len(receiptData) == 0 || len(receiptData) > maxReviewBuildReceiptBytes {
		return registryReviewBuildReceipt{}, fmt.Errorf("handoff is missing its build receipt or it exceeds the receipt byte bound")
	}
	receipt, err := decodeReviewedBuildReceipt(receiptData, expectedReceipt)
	if err != nil {
		return registryReviewBuildReceipt{}, err
	}
	proof, err := bindReviewedBuild(receipt, handoff.Review)
	if err != nil {
		return registryReviewBuildReceipt{}, err
	}
	if err := proof.verifyHandoff(ctx, handoff.Workspace); err != nil {
		return registryReviewBuildReceipt{}, err
	}
	return receipt, nil
}

func (proof reviewedBuildProof) verifyHandoff(ctx context.Context, files map[string][]byte) (err error) {
	receipt := proof.receipt
	required := []string{projectmanifest.FileName, lockfile.FileName, packagesource.FileName, registryReviewBuildPath, receipt.Build.Artifact.Path}
	for _, name := range required {
		if len(files[name]) == 0 {
			return fmt.Errorf("missing required handoff input %q", name)
		}
	}
	if len(files[packagesource.FileName]) > packagesource.MaxPlanBytes || len(files[lockfile.FileName]) > lockfile.MaxBytes {
		return fmt.Errorf("handoff source plan or lock exceeds its byte bound")
	}
	directory, err := os.MkdirTemp("", "fairyc-review-handoff-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(directory)) }()
	stage, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer stage.Close()
	if err := stage.WriteFile(packagesource.FileName, files[packagesource.FileName], 0o600); err != nil {
		return err
	}
	if err := stage.WriteFile(lockfile.FileName, files[lockfile.FileName], 0o600); err != nil {
		return err
	}
	if _, err := reviewedWorkspaceInputDigest(stage, receipt); err != nil {
		return err
	}
	plan, err := packagesource.Parse(files[packagesource.FileName])
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == packagesource.FileName || name == lockfile.FileName {
			continue
		}
		if reviewPathsOverlap(name, packagesource.CachePath) {
			return fmt.Errorf("handoff cannot supply source cache input %q", name)
		}
		for _, pin := range plan.Packages {
			if reviewPathsOverlap(name, pin.Path) {
				return fmt.Errorf("handoff cannot replace locked registry input %q", name)
			}
		}
		if err := writeHandoffFile(stage, name, files[name]); err != nil {
			return fmt.Errorf("stage handoff input %q: %w", name, err)
		}
	}
	if _, err := packagesource.ImportReviewedSources(ctx, stage, proof.bundle.Sources); err != nil {
		return fmt.Errorf("import reviewed registry sources: %w", err)
	}
	if receipt.Build.Schema == "fairyc.workspace-build-receipt/v1" {
		// No registry paths are accepted from the handoff. Restore only the
		// archives authenticated against the historical lock in the private stage.
		manifest, err := projectmanifest.Parse(files[projectmanifest.FileName])
		if err != nil {
			return err
		}
		restore := make(map[string]bool, len(plan.Packages))
		for _, pin := range plan.Packages {
			restore[pin.Path] = true
		}
		if err := packagesource.StageCachedReviewSources(ctx, stage, stage, stage, plan, manifest, restore, false); err != nil {
			return err
		}
	} else if _, err := (packagesource.Fetcher{}).FetchLockedOffline(ctx, directory); err != nil {
		return fmt.Errorf("restore reviewed registry sources offline: %w", err)
	}
	return proof.verifyFiles(ctx, stage, func(candidate workspaceloader.Workspace, native []registryReviewNativeFile) error {
		expected := make(map[string]bool, len(files))
		for _, name := range required {
			expected[name] = true
		}
		err := visitReviewedHandoffInputs(ctx, stage, candidate, plan, files[projectmanifest.FileName], native,
			func(name string, data []byte) error {
				if contents, found := files[name]; !found || !bytes.Equal(contents, data) {
					return fmt.Errorf("handoff input %q differs from the verified workspace", name)
				}
				expected[name] = true
				return nil
			})
		if err != nil {
			return err
		}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if !expected[name] {
				return fmt.Errorf("unexpected handoff input %q", name)
			}
		}
		return nil
	})
}

func writeHandoffFile(root *os.Root, name string, data []byte) error {
	if err := root.MkdirAll(path.Dir(name), 0o700); err != nil {
		return err
	}
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Close())
}
