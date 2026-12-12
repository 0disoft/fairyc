package packagesource

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/projectmanifest"
)

func readFetchLock(root *os.Root, manifest projectmanifest.Manifest) (lockfile.Document, error) {
	lock, _, err := readFetchLockBytes(root, manifest)
	return lock, err
}

func readFetchLockBytes(root *os.Root, manifest projectmanifest.Manifest) (lockfile.Document, []byte, error) {
	return readSourceLock(root, manifest, lockfile.Parse)
}

func readSourceLock(root *os.Root, manifest projectmanifest.Manifest, parse func([]byte) (lockfile.Document, error)) (lockfile.Document, []byte, error) {
	data, err := readRegular(root, lockfile.FileName, lockfile.MaxBytes)
	if err != nil {
		return lockfile.Document{}, nil, fmt.Errorf("locked fetch requires a valid %s: %w", lockfile.FileName, err)
	}
	lock, err := parse(data)
	if err != nil {
		return lockfile.Document{}, nil, fmt.Errorf("locked fetch requires a valid %s: %w", lockfile.FileName, err)
	}
	for _, record := range lock.Packages {
		if record.ID == lock.Root && record.PackageUID == manifest.Package.UID &&
			record.Version == manifest.Package.Version && lock.Language == manifest.Package.Language {
			return lock, data, nil
		}
	}
	return lockfile.Document{}, nil, fmt.Errorf("%s root package identity differs from %s", lockfile.FileName, projectmanifest.FileName)
}

func verifyLockedSource(lock lockfile.Document, pin Pin, b bundle) error {
	var files []packagecontent.File
	for name, contents := range b.files {
		relative, found := strings.CutPrefix(name, b.sourceRoot+"/")
		if found && path.Ext(relative) == ".fy" {
			files = append(files, packagecontent.File{Path: relative, Bytes: contents})
		}
	}
	digest, err := packagecontent.Compute(files)
	if err != nil {
		return err
	}
	digestText := digest.String()
	matched := false
	for _, record := range lock.Packages {
		if record.Role != packagegraph.RoleDependency || record.LocalPath != pin.Path {
			continue
		}
		if record.PackageUID != pin.PackageUID || record.Version != pin.Version || record.SourceDigest != digestText {
			return fmt.Errorf("package identity or source digest differs from %s", lockfile.FileName)
		}
		matched = true
	}
	if !matched {
		return fmt.Errorf("package is absent from %s", lockfile.FileName)
	}
	return nil
}

func (request *lockedFetch) restore(ctx context.Context, root *os.Root, plan Plan, manifest projectmanifest.Manifest) (Result, error) {
	var result Result
	lock, err := readFetchLock(root, manifest)
	if err != nil {
		return result, err
	}
	type pendingInstall struct {
		index   int
		archive bundle
	}
	var pending []pendingInstall
	request.actions = make([]FetchAction, 0, len(plan.Packages))
	err = visitVerifiedSourceArchives(ctx, plan, manifest.Package.Language, "fetch", cachedSourceArchives(root),
		func(pin Pin, _ []byte, extracted bundle) error {
			if err := verifyLockedSource(lock, pin, extracted); err != nil {
				return err
			}
			reuse, err := inspectDestination(ctx, root, pin, extracted)
			if err != nil {
				return err
			}
			action := FetchAction{Path: pin.Path, PackageUID: pin.PackageUID, Version: pin.Version, SHA256: pin.SHA256, Action: "install"}
			if reuse {
				action.Action = "reuse"
				result.Reused++
				result.Packages++
			} else if request.dryRun {
				result.Installed++
				result.Packages++
			} else {
				pending = append(pending, pendingInstall{len(request.actions), extracted})
			}
			request.actions = append(request.actions, action)
			result.CacheHits++
			return nil
		})
	if err != nil {
		return Result{}, err
	}
	// Publish only after every archive and existing destination has passed.
	for _, item := range pending {
		before := result.Reused
		if err := publishFetchedPackage(ctx, root, plan.Packages[item.index], item.archive, &result); err != nil {
			return result, err
		}
		// An identical tree may have appeared between inspection and publication.
		if result.Reused != before {
			request.actions[item.index].Action = "reuse"
		}
	}
	return result, ctx.Err()
}

// directory checks every parent, including case aliases and symlinks.
// Only a missing directory is eligible for installation.
func inspectDestination(ctx context.Context, root *os.Root, pin Pin, extracted bundle) (bool, error) {
	if err := directory(root, pin.Path, false); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, verifyTree(ctx, root, pin.Path, extracted)
}
