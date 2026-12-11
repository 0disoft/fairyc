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
	"reflect"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type registryManifestChange struct {
	Binding string `json:"binding"`
	Path    string `json:"path"`
	Before  string `json:"before"`
	After   string `json:"after"`
}

type registryReviewLock struct {
	BeforeSHA256 string          `json:"beforeSha256"`
	AfterSHA256  string          `json:"afterSha256"`
	Before       json.RawMessage `json:"before"`
	After        json.RawMessage `json:"after"`
}

type registryUpdateReview struct {
	Effects  *registryEffectDelta         `json:"effects,omitempty"`
	Schema   string                       `json:"schema"`
	Proposal packagesource.UpdateProposal `json:"proposal"`
	Manifest registryManifestChange       `json:"manifest"`
	Lock     registryReviewLock           `json:"lock"`
	Check    string                       `json:"check"`
}

type registryBatchUpdateReview struct {
	Effects  *registryEffectDelta         `json:"effects,omitempty"`
	Schema   string                       `json:"schema"`
	Proposal packagesource.UpdateProposal `json:"proposal"`
	Manifest []registryManifestChange     `json:"manifest"`
	Lock     registryReviewLock           `json:"lock"`
	LockDiff registryReviewLockDiff       `json:"lockDiff"`
	Check    string                       `json:"check"`
}

const registrySingleTransferReviewSchema = "fairyc.registry-update-single-review/v1"

type registryReviewLockDiff struct {
	AddedPackages       []string                    `json:"addedPackages"`
	RemovedPackages     []string                    `json:"removedPackages"`
	AddedDependencies   []lockfile.DependencyRecord `json:"addedDependencies"`
	RemovedDependencies []lockfile.DependencyRecord `json:"removedDependencies"`
}

func runRegistryUpdateReview(sourceRoot string, original *os.Root, requests, plan []byte, proposal packagesource.UpdateProposal, batch bool, transfer *registryReviewTransfer, effectMode string, stdout, stderr io.Writer) (exitCode int) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fail := func(err error) int {
		if code, handled := stableWorkspaceLoadFailure(stderr, err); handled {
			return code
		}
		return packageFailure(stderr, fmt.Errorf("registry update review: %w", err))
	}
	var lockHash [sha256.Size]byte
	workspace, _, err := loadWorkspaceWithLockDigest(sourceRoot, true, &lockHash)
	if err != nil {
		return fail(err)
	}
	originalLock, err := readPackageReview(original, lockfile.FileName, lockfile.MaxBytes)
	if err != nil {
		return fail(err)
	}
	if sha256.Sum256(originalLock) != lockHash {
		return fail(fmt.Errorf("%s changed during review preparation", lockfile.FileName))
	}
	if transfer != nil && transfer.replay != nil {
		if transfer.replay.SourcePlanSHA256 != fmt.Sprintf("%x", sha256.Sum256(plan)) ||
			transfer.replay.Review.Lock.BeforeSHA256 != fmt.Sprintf("%x", lockHash) {
			return fail(fmt.Errorf("review bundle baseline differs from the local source plan or lock"))
		}
	}
	currentLock, err := lockfile.Parse(originalLock)
	if err != nil {
		return fail(err)
	}
	rootPackage, found := workspace.Package(".")
	if !found {
		return fail(fmt.Errorf("workspace has no root package"))
	}
	singleTransfer := transfer != nil && transfer.single
	changes, err := reviewDependencyChanges(rootPackage.Manifest, proposal, requests, batch && !singleTransfer)
	if err != nil {
		return fail(err)
	}
	updatedPaths := make(map[string]bool, len(changes))
	manifestChanges := make([]registryManifestChange, 0, len(changes))
	for i, change := range proposal.Changes {
		oldPackage, found := workspace.Package(change.Before.Path)
		if !found || oldPackage.Manifest.Package.UID != change.Before.PackageUID ||
			oldPackage.Manifest.Package.Version != change.Before.Version {
			return fail(fmt.Errorf("current source pin differs from the locked dependency"))
		}
		updatedPaths[change.After.Path] = true
		manifestChanges = append(manifestChanges, registryManifestChange{
			Binding: changes[i].Before.Binding, Path: change.After.Path, Before: change.Before.Version, After: change.After.Version,
		})
	}
	manifestBytes, err := readReviewPackageManifest(original, rootPackage)
	if err != nil {
		return fail(err)
	}
	newManifest, manifest, err := projectmanifest.ReviewDependencyVersions(manifestBytes, changes)
	if err != nil {
		return fail(err)
	}
	var native []registryReviewNativeFile
	bindNative := transfer != nil && (transfer.replay == nil || transfer.replay.Schema != registryReviewBundleSchema)
	if bindNative {
		native, err = loadRegistryReviewNativeInputs(ctx, original, transfer.verifyNative)
		if err != nil {
			return fail(err)
		}
		if transfer.replay != nil && !slices.Equal(nativeReviewEvidence(native), transfer.replay.NativeInputs) {
			return fail(fmt.Errorf("review bundle native inputs differ from the local workspace"))
		}
	} else if transfer != nil && transfer.workspaceOutput != "" {
		if err := checkLegacyReviewNativeInputs(original); err != nil {
			return fail(err)
		}
	}
	var stage *os.Root
	var publication *registryReviewWorkspacePublication
	if transfer != nil && transfer.workspaceOutput != "" {
		publication, err = prepareRegistryReviewWorkspace(original, workspace, transfer.workspaceOutput, native)
		if err != nil {
			return fail(err)
		}
		defer func() {
			if err := publication.close(); err != nil {
				if code := packageFailure(stderr, err); exitCode == ExitSuccess || code == ExitInternalFailure {
					exitCode = code
				}
			}
		}()
		stage = publication.stage
	} else {
		temporary, err := os.MkdirTemp("", "fairyc-update-review-")
		if err != nil {
			return fail(err)
		}
		defer os.RemoveAll(temporary)
		stage, err = os.OpenRoot(temporary)
		if err != nil {
			return fail(err)
		}
		defer stage.Close()
	}
	newPlan, err := json.Marshal(proposal.Resolution.SourcePlan)
	if err != nil {
		return fail(err)
	}
	if err := stage.WriteFile(packagesource.FileName, newPlan, 0600); err != nil {
		return fail(err)
	}
	if err := stageLocalReviewPackages(ctx, original, stage, workspace, proposal.Resolution.SourcePlan, newManifest); err != nil {
		return fail(err)
	}
	cache := original
	if transfer != nil && transfer.replay != nil {
		if err := transfer.stageReplaySources(ctx, stage); err != nil {
			return fail(err)
		}
		cache = stage
	}
	retainArchives := transfer != nil && transfer.replay == nil
	if err := packagesource.StageCachedReviewSources(ctx, original, cache, stage, proposal.Resolution.SourcePlan, manifest, updatedPaths, retainArchives); err != nil {
		return fail(err)
	}
	if err := stageRegistryReviewNativeInputs(ctx, stage, native, proposal.Resolution.SourcePlan); err != nil {
		return fail(err)
	}
	candidate, err := workspaceloader.LoadWithSDKPin(stage.Name(), currentLock.SDKPin)
	if err != nil {
		return fail(err)
	}
	candidateLock, err := lockfile.FromWorkspace(candidate)
	if err != nil {
		return fail(err)
	}
	newLock, err := lockfile.Marshal(candidateLock)
	if err != nil {
		return fail(err)
	}
	if err := stage.WriteFile(lockfile.FileName, newLock, 0600); err != nil {
		return fail(err)
	}
	if err := lockfile.MatchesWorkspace(candidateLock, candidate); err != nil {
		return fail(err)
	}
	var check bytes.Buffer
	if code := checkLoadedWorkspace(candidate, "verified", workspaceCheckOptions{stable: true}, &check, stderr); code != ExitSuccess {
		return code
	}
	var effects *registryEffectDelta
	if effectMode != "" {
		var code int
		effects, code = reviewUpdateEffects(ctx, workspace, candidate, rootPackage.Manifest.Package.UID, stderr)
		if code != ExitSuccess {
			return code
		}
		if effectMode == "--deny-new-effects" && effects.Decision != "pass" {
			return fail(fmt.Errorf("effect policy rejected update: %s", strings.Join(effects.Reasons, ", ")))
		}
	}
	if transfer != nil && transfer.verifyNative && !transfer.build {
		options, err := stableNativeTargetOptions(ctx, stableNativeOptions{locked: true, verifyNative: true})
		if err != nil {
			return fail(err)
		}
		if _, code := compileWorkspace(stage.Name(), options, workspaceCompilePolicy{stableDiagnostics: true}, stderr); code != ExitSuccess {
			return code
		}
	}
	match, err := workspaceloader.NewLockedFileSnapshot(workspace, lockHash).Matches(ctx, nil)
	if err != nil {
		return fail(err)
	}
	if !match {
		return fail(fmt.Errorf("workspace changed during review"))
	}
	currentPlan, err := readPackageReview(original, packagesource.FileName, packagesource.MaxPlanBytes)
	if err != nil {
		return fail(err)
	}
	if !bytes.Equal(plan, currentPlan) {
		return fail(fmt.Errorf("%s changed during review", packagesource.FileName))
	}
	nativeEvidence := nativeReviewEvidence(native)
	if bindNative {
		current, err := loadRegistryReviewNativeInputs(ctx, original, transfer.verifyNative)
		if err != nil {
			return fail(err)
		}
		if !slices.Equal(nativeEvidence, nativeReviewEvidence(current)) {
			return fail(fmt.Errorf("native project inputs changed during review"))
		}
	}
	lock := registryReviewLock{
		BeforeSHA256: fmt.Sprintf("%x", lockHash), AfterSHA256: fmt.Sprintf("%x", sha256.Sum256(newLock)),
		Before: originalLock, After: newLock,
	}
	checkSummary := strings.TrimSuffix(check.String(), "\n")
	var review any
	var buildReceipt []byte
	if batch {
		schema := "fairyc.registry-update-batch-review/v1"
		if singleTransfer {
			schema = registrySingleTransferReviewSchema
		}
		report := registryBatchUpdateReview{
			Schema: schema, Proposal: proposal,
			Manifest: manifestChanges, Lock: lock, LockDiff: reviewLockDiff(currentLock, candidateLock), Check: checkSummary,
		}
		if transfer == nil {
			report.Effects = effects
		}
		review = report
		if transfer != nil {
			receipt, err := transfer.finish(ctx, sourceRoot, stage, plan, report, nativeEvidence)
			if err != nil {
				return fail(err)
			}
			if receipt != nil {
				review = receipt
			} else if transfer.build {
				var code int
				buildReceipt, code, err = transfer.buildReviewedWorkspace(ctx, stage, candidate, newPlan, report, stderr)
				if code != ExitSuccess {
					return code
				}
				if err != nil {
					return fail(err)
				}
			} else if transfer.stableReplay {
				receipt := transfer.replayReceipt(report)
				receipt.Effects = effects
				review = receipt
			}
		}
		if publication != nil {
			if err := publication.publish(ctx); err != nil {
				return fail(err)
			}
		}
	} else {
		review = registryUpdateReview{
			Schema: "fairyc.registry-update-review/v1", Proposal: proposal,
			Manifest: manifestChanges[0], Lock: lock, Check: checkSummary, Effects: effects,
		}
	}
	if buildReceipt != nil {
		if _, err := stdout.Write(buildReceipt); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	if err := json.NewEncoder(stdout).Encode(review); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func reviewDependencyChanges(manifest projectmanifest.Manifest, proposal packagesource.UpdateProposal, requests []byte, batch bool) ([]projectmanifest.DependencyVersionChange, error) {
	if batch {
		if len(proposal.Changes) < 2 {
			return nil, fmt.Errorf("batch review requires at least two direct dependency version changes")
		}
	} else if len(proposal.Changes) != 1 || proposal.Changes[0].Before.Version == proposal.Changes[0].After.Version {
		return nil, fmt.Errorf("review requires one direct dependency version change")
	}
	var requested packagesource.RegistryRequests
	if err := json.Unmarshal(requests, &requested); err != nil {
		return nil, err
	}
	versions := make(map[string]string, len(requested.Packages))
	for _, request := range requested.Packages {
		versions[request.Path] = request.Version
	}
	changes := make([]projectmanifest.DependencyVersionChange, 0, len(proposal.Changes))
	for _, change := range proposal.Changes {
		if change.Before.Version == change.After.Version {
			return nil, fmt.Errorf("batch review requires a version change for %s", change.After.Path)
		}
		if versions[change.After.Path] != change.After.Version {
			return nil, fmt.Errorf("review requires an exact requested version for %s", change.After.Path)
		}
		dependency, err := reviewDependencyBinding(manifest, change.Before)
		if err != nil {
			return nil, err
		}
		changes = append(changes, projectmanifest.DependencyVersionChange{Before: dependency, After: change.After.Version})
	}
	return changes, nil
}

func reviewDependencyBinding(manifest projectmanifest.Manifest, before packagesource.Pin) (projectmanifest.Dependency, error) {
	var selected projectmanifest.Dependency
	for _, dependency := range manifest.Dependencies {
		if dependency.Path == before.Path {
			if selected.Binding != "" || dependency.Version != before.Version {
				return projectmanifest.Dependency{}, fmt.Errorf("review requires one matching direct dependency binding")
			}
			selected = dependency
		}
	}
	if selected.Binding == "" {
		return projectmanifest.Dependency{}, fmt.Errorf("review can only change a direct dependency")
	}
	return selected, nil
}

// Lock documents already sort package IDs and dependency triples canonically.
func reviewLockDiff(before, after lockfile.Document) registryReviewLockDiff {
	missingPackages := func(source, other []lockfile.PackageRecord) []string {
		ids := make(map[string]bool, len(other))
		for _, record := range other {
			ids[record.ID] = true
		}
		missing := []string{}
		for _, record := range source {
			if !ids[record.ID] {
				missing = append(missing, record.ID)
			}
		}
		return missing
	}
	missingDependencies := func(source, other []lockfile.DependencyRecord) []lockfile.DependencyRecord {
		edges := make(map[lockfile.DependencyRecord]bool, len(other))
		for _, record := range other {
			edges[record] = true
		}
		missing := []lockfile.DependencyRecord{}
		for _, record := range source {
			if !edges[record] {
				missing = append(missing, record)
			}
		}
		return missing
	}
	return registryReviewLockDiff{
		AddedPackages: missingPackages(after.Packages, before.Packages), RemovedPackages: missingPackages(before.Packages, after.Packages),
		AddedDependencies: missingDependencies(after.Dependencies, before.Dependencies), RemovedDependencies: missingDependencies(before.Dependencies, after.Dependencies),
	}
}

func readReviewPackageManifest(original *os.Root, pkg workspaceloader.Package) ([]byte, error) {
	name := path.Join(pkg.Path, projectmanifest.FileName)
	data, err := readPackageReview(original, name, projectmanifest.MaxBytes)
	if err != nil {
		return nil, err
	}
	manifest, err := projectmanifest.Parse(data)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(manifest, pkg.Manifest) {
		return nil, fmt.Errorf("manifest changed during review preparation: %s", name)
	}
	return data, nil
}

func stageLocalReviewPackages(ctx context.Context, original, stage *os.Root, workspace workspaceloader.Workspace, plan packagesource.Plan, rootManifest []byte) error {
	write := func(name string, data []byte) error {
		if err := stage.MkdirAll(path.Dir(name), 0700); err != nil {
			return err
		}
		return stage.WriteFile(name, data, 0600)
	}
	return visitLocalReviewPackages(ctx, original, workspace, plan, rootManifest, write)
}

func visitLocalReviewPackages(ctx context.Context, original *os.Root, workspace workspaceloader.Workspace, plan packagesource.Plan, rootManifest []byte, visit func(string, []byte) error) error {
	pinned := make(map[string]bool, len(plan.Packages))
	for _, item := range plan.Packages {
		pinned[item.Path] = true
	}
	write := func(name string, data []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return visit(name, data)
	}
	for _, pkg := range workspace.Packages {
		if pkg.SourceKind != workspaceloader.SourceKindLocal || pinned[pkg.Path] {
			continue
		}
		manifest := rootManifest
		if pkg.Path != "." {
			var err error
			manifest, err = readReviewPackageManifest(original, pkg)
			if err != nil {
				return err
			}
		}
		if err := write(path.Join(pkg.Path, projectmanifest.FileName), manifest); err != nil {
			return err
		}
		for _, file := range pkg.Sources {
			if err := write(path.Join(pkg.Path, pkg.Manifest.Package.Source, file.Path), file.Bytes); err != nil {
				return err
			}
		}
	}
	return nil
}
