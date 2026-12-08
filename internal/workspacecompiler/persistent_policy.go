package workspacecompiler

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/hir"
)

var errPersistentBuildIdentity = errors.New("persistent cache compiler identity unavailable")

func (policy *PersistentConfiguration) deferredBuildIdentity(encode func(string) string) func() (string, error) {
	return sync.OnceValues(func() (string, error) {
		identity, err := policy.ResolveCompilerBuild()
		if err != nil {
			return "", fmt.Errorf("%w: %w", errPersistentBuildIdentity, err)
		}
		if identity == (buildidentity.Identity{}) {
			return "", errPersistentBuildIdentity
		}
		return encode(identity.String()), nil
	})
}

// Independent immutable records can be decoded together. Limit the additional
// live decode buffers and keep reassembly in the original package order.
func readPersistentLookups[T any](ctx context.Context, owners []hir.PackageID, read func(hir.PackageID) T) ([]T, error) {
	results := make([]T, len(owners))
	workers := min(len(owners), runtime.GOMAXPROCS(0), 4)
	readBatch := func(start int) {
		for index := start; index < len(owners) && ctx.Err() == nil; index += workers {
			results[index] = read(owners[index])
		}
	}
	var pending sync.WaitGroup
	for start := 1; start < workers; start++ {
		pending.Go(func() { readBatch(start) })
	}
	if workers != 0 {
		readBatch(0)
	}
	pending.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// If any directory is absent, none of the remaining artifact bodies can be
// used. Opening and verifying each of them would only duplicate the compiler's
// work below. Existing directories are hints and never count as cache hits.
func persistentLookupOwners[K any](ctx context.Context, owners []hir.PackageID, keys map[hir.PackageID]K, mayContain func(K) bool, skipIncomplete bool, report *Report) ([]hir.PackageID, error) {
	if !skipIncomplete || len(owners) < 2 {
		return owners, nil
	}
	missing := 0
	for _, id := range owners {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !mayContain(keys[id]) {
			missing++
		}
	}
	if missing == 0 {
		return owners, nil
	}
	report.Misses = missing
	report.Uninspected = len(owners) - missing
	return nil, nil
}
