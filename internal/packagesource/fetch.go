package packagesource

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/0disoft/fairyc/internal/projectmanifest"
)

const fetchLock = ".fairyc-fetch.lock"

type Result struct {
	Packages, Downloaded, CacheHits, Installed, Reused int
}

// Fetch prepares exact local members. It never runs package code or updates either manifest/lock.
func (f Fetcher) Fetch(ctx context.Context, workspace string, offline bool) (Result, error) {
	return f.fetch(ctx, workspace, offline, nil)
}

// FetchLockedOffline restores only cached sources verified against fairy.lock.
func (f Fetcher) FetchLockedOffline(ctx context.Context, workspace string) (Result, error) {
	result, _, err := f.RestoreOffline(ctx, workspace, false)
	return result, err
}

// FetchAction intentionally excludes transport URLs and local cache paths.
type FetchAction struct {
	Path       string `json:"path"`
	PackageUID string `json:"packageUid"`
	Version    string `json:"version"`
	SHA256     string `json:"sha256"`
	Action     string `json:"action"`
}

type lockedFetch struct {
	dryRun  bool
	actions []FetchAction
}

// RestoreOffline checks locked archives and destinations in plan order.
// In dry-run mode counts describe proposed actions. No writes are attempted.
func (f Fetcher) RestoreOffline(ctx context.Context, workspace string, dryRun bool) (Result, []FetchAction, error) {
	request := &lockedFetch{dryRun: dryRun}
	result, err := f.fetch(ctx, workspace, true, request)
	if err != nil {
		return result, nil, err
	}
	return result, request.actions, nil
}

func (f Fetcher) fetch(ctx context.Context, workspace string, offline bool, locked *lockedFetch) (result Result, err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	info, err := os.Lstat(workspace)
	if err != nil {
		return result, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return result, fmt.Errorf("source workspace must be a non-symlink directory")
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return result, err
	}
	defer root.Close()
	data, err := readRegular(root, FileName, MaxPlanBytes)
	if err != nil {
		return result, err
	}
	plan, err := Parse(data)
	if err != nil {
		return result, err
	}
	data, err = readRegular(root, projectmanifest.FileName, projectmanifest.MaxBytes)
	if err != nil {
		return result, err
	}
	manifest, err := projectmanifest.Parse(data)
	if err != nil {
		return result, err
	}
	if err := Bind(plan, manifest); err != nil {
		return result, err
	}
	if locked != nil && locked.dryRun {
		if _, err := root.Lstat(fetchLock); err == nil {
			return result, fmt.Errorf("exclusive package fetch lock already exists")
		} else if !errors.Is(err, os.ErrNotExist) {
			return result, err
		}
		return locked.restore(ctx, root, plan, manifest)
	}
	if err := root.Mkdir(fetchLock, 0700); err != nil {
		return result, fmt.Errorf("cannot acquire exclusive package fetch lock: %w", err)
	}
	defer func() { err = errors.Join(err, root.Remove(fetchLock)) }()
	if locked != nil {
		return locked.restore(ctx, root, plan, manifest)
	}
	// The value receiver owns this operation's default connection pool. Reuse it
	// across package downloads, then close it once; never close caller clients.
	if !offline && f.Client == nil {
		f.Client = newSourceHTTPClient()
		defer f.Client.CloseIdleConnections()
	}
	var compressed, expanded, files int
	for _, pin := range plan.Packages {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		b, data, hit, err := f.prepareWithin(ctx, root, pin, manifest.Package.Language, offline, MaxTotalBytes-compressed, MaxTotalBytes-expanded, MaxFiles-files)
		if err != nil {
			return result, fmt.Errorf("fetch %s: %w", pin.Path, err)
		}
		compressed += len(data)
		expanded += b.bytes
		files += len(b.files)
		if compressed > MaxTotalBytes || expanded > MaxTotalBytes || files > MaxFiles {
			return result, fmt.Errorf("combined source fetch byte/file limit exceeded")
		}
		if !hit {
			if err := storeArchive(root, pin, data); err != nil {
				return result, err
			}
			result.Downloaded++
		} else {
			result.CacheHits++
		}
		if err := publishFetchedPackage(ctx, root, pin, b, &result); err != nil {
			return result, err
		}
	}
	return result, ctx.Err()
}

func publishFetchedPackage(ctx context.Context, root *os.Root, pin Pin, b bundle, result *Result, options ...sourcePublishOptions) error {
	installed, err := publish(ctx, root, pin, b, options...)
	// A rename may have committed before cancellation was observed.
	if installed {
		result.Installed++
		result.Packages++
	} else if err == nil {
		result.Reused++
		result.Packages++
	}
	if err != nil {
		return fmt.Errorf("publish %s: %w", pin.Path, err)
	}
	return nil
}
