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

// A directory probe can suppress redundant publication, never authorize
// execution of cached MIR. An incomplete set still lowers the current program
// and only prepares replacement records for definitely missing owners.
func persistentLookupOwners[K any](ctx context.Context, owners []hir.PackageID, keys map[hir.PackageID]K, mayContain func(K) bool, skipIncomplete bool, report *Report) (lookup, publish []hir.PackageID, err error) {
	if !skipIncomplete || len(owners) < 2 {
		return owners, nil, nil
	}
	var missing []hir.PackageID
	for _, id := range owners {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if !mayContain(keys[id]) {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return owners, nil, nil
	}
	report.Misses = len(missing)
	report.Uninspected = len(owners) - len(missing)
	return nil, missing, nil
}
