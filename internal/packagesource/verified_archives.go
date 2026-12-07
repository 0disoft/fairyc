package packagesource

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"

	"github.com/0disoft/fairyc/internal/projectmanifest"
)

type sourceArchiveReader func(Pin, int) ([]byte, error)

func cacheArchiveName(pin Pin) string { return path.Join(CachePath, pin.SHA256+".zip") }

func readCachedSourceArchive(root *os.Root, pin Pin, limit int) ([]byte, error) {
	name := cacheArchiveName(pin)
	data, err := readRegular(root, name, int64(limit))
	if errors.Is(err, os.ErrNotExist) {
		if aliasErr := rejectCaseAlias(root, CachePath, path.Base(name)); aliasErr != nil {
			return nil, aliasErr
		}
	}
	return data, err
}

func cachedSourceArchives(root *os.Root) sourceArchiveReader {
	return func(pin Pin, limit int) ([]byte, error) {
		data, err := readCachedSourceArchive(root, pin, limit)
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("offline source cache miss: %s", pin.Path)
		}
		return data, err
	}
}

func visitVerifiedSourceArchives(ctx context.Context, plan Plan, language, operation string, read sourceArchiveReader,
	visit func(pin Pin, data []byte, verified bundle) error,
) error {
	var compressed, expanded, files int
	for _, pin := range plan.Packages {
		if err := ctx.Err(); err != nil {
			return err
		}
		limit := min(MaxArchiveBytes, MaxTotalBytes-compressed)
		if limit <= 0 || expanded >= MaxTotalBytes || files >= MaxFiles {
			if operation == "fetch" {
				return fmt.Errorf("fetch %s: source fetch budget exhausted", pin.Path)
			}
			return fmt.Errorf("source archive byte or file budget exhausted")
		}
		data, err := read(pin, limit)
		if err != nil {
			return fmt.Errorf("%s %s: %w", operation, pin.Path, err)
		}
		verified, err := verifySourceArchive(ctx, data, pin, language, MaxTotalBytes-expanded, MaxFiles-files)
		if err == nil {
			err = visit(pin, data, verified)
		}
		if err != nil {
			return fmt.Errorf("%s %s: %w", operation, pin.Path, err)
		}
		compressed += len(data)
		expanded += verified.bytes
		files += len(verified.files)
	}
	return ctx.Err()
}

// StageCachedReviewSources installs signed-plan archives into a caller-owned
// temporary workspace. It reads the original cache and may write only the stage.
func StageCachedReviewSources(ctx context.Context, cache, stage *os.Root, plan Plan, manifest projectmanifest.Manifest, updatedPaths map[string]bool) error {
	if err := Bind(plan, manifest); err != nil {
		return err
	}
	return visitVerifiedSourceArchives(ctx, plan, manifest.Package.Language, "source archive", cachedSourceArchives(cache), func(pin Pin, _ []byte, verified bundle) error {
		if !updatedPaths[pin.Path] {
			if err := verifyTree(ctx, cache, pin.Path, verified); err != nil {
				return fmt.Errorf("unchanged source differs from the current installed tree: %w", err)
			}
		}
		_, err := publish(ctx, stage, pin, verified)
		return err
	})
}
