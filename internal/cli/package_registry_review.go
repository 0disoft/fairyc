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
	Schema   string                       `json:"schema"`
	Proposal packagesource.UpdateProposal `json:"proposal"`
	Manifest registryManifestChange       `json:"manifest"`
	Lock     registryReviewLock           `json:"lock"`
	Check    string                       `json:"check"`
}

func runRegistryUpdateReview(sourceRoot string, original *os.Root, requests, plan []byte, proposal packagesource.UpdateProposal, stdout, stderr io.Writer) int {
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
	currentLock, err := lockfile.Parse(originalLock)
	if err != nil {
		return fail(err)
	}
	rootPackage, found := workspace.Package(".")
	if !found {
		return fail(fmt.Errorf("workspace has no root package"))
	}
	dependency, err := reviewDependency(rootPackage.Manifest, proposal, requests)
	if err != nil {
		return fail(err)
	}
	change := proposal.Changes[0]
	oldPackage, found := workspace.Package(change.Before.Path)
	if !found || oldPackage.Manifest.Package.UID != change.Before.PackageUID ||
		oldPackage.Manifest.Package.Version != change.Before.Version {
		return fail(fmt.Errorf("current source pin differs from the locked dependency"))
	}
	manifestBytes, err := readReviewPackageManifest(original, rootPackage)
	if err != nil {
		return fail(err)
	}
	newManifest, manifest, err := projectmanifest.ReviewDependencyVersion(manifestBytes, dependency, change.After.Version)
	if err != nil {
		return fail(err)
	}
	temporary, err := os.MkdirTemp("", "fairyc-update-review-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(temporary)
	stage, err := os.OpenRoot(temporary)
	if err != nil {
		return fail(err)
	}
	defer stage.Close()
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
	if err := packagesource.StageCachedReviewSources(ctx, original, stage, proposal.Resolution.SourcePlan, manifest, change.After.Path); err != nil {
		return fail(err)
	}
	candidate, err := workspaceloader.LoadWithSDKPin(temporary, currentLock.SDKPin)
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
	review := registryUpdateReview{
		Schema: "fairyc.registry-update-review/v1", Proposal: proposal,
		Manifest: registryManifestChange{Binding: dependency.Binding, Path: dependency.Path, Before: dependency.Version, After: change.After.Version},
		Lock: registryReviewLock{
			BeforeSHA256: fmt.Sprintf("%x", lockHash), AfterSHA256: fmt.Sprintf("%x", sha256.Sum256(newLock)),
			Before: originalLock, After: newLock,
		},
		Check: strings.TrimSuffix(check.String(), "\n"),
	}
	if err := json.NewEncoder(stdout).Encode(review); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func reviewDependency(manifest projectmanifest.Manifest, proposal packagesource.UpdateProposal, requests []byte) (projectmanifest.Dependency, error) {
	if len(proposal.Changes) != 1 || proposal.Changes[0].Before.Version == proposal.Changes[0].After.Version {
		return projectmanifest.Dependency{}, fmt.Errorf("review requires one direct dependency version change")
	}
	change := proposal.Changes[0]
	var requested packagesource.RegistryRequests
	if err := json.Unmarshal(requests, &requested); err != nil {
		return projectmanifest.Dependency{}, err
	}
	exact := false
	for _, request := range requested.Packages {
		if request.Path == change.After.Path && request.Version == change.After.Version {
			exact = true
			break
		}
	}
	if !exact {
		return projectmanifest.Dependency{}, fmt.Errorf("review requires an exact requested version for %s", change.After.Path)
	}
	var selected projectmanifest.Dependency
	for _, dependency := range manifest.Dependencies {
		if dependency.Path == change.Before.Path {
			if selected.Binding != "" || dependency.Version != change.Before.Version {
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
	pinned := make(map[string]bool, len(plan.Packages))
	for _, item := range plan.Packages {
		pinned[item.Path] = true
	}
	write := func(name string, data []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := stage.MkdirAll(path.Dir(name), 0700); err != nil {
			return err
		}
		return stage.WriteFile(name, data, 0600)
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
