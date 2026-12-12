package workspacecompiler

import (
	"context"
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// CheckBundle uses a private staging cache. Export must lower from source,
// import must reassemble every owner without a fallback or repair.
func CheckBundle(ctx context.Context, w workspaceloader.Workspace, cfg Configuration, importing bool) ([]packagecache.Key, error) {
	p, err := Prepare(w)
	if err != nil {
		return nil, err
	}
	storage, err := w.SDKStorageOwners()
	if err != nil {
		return nil, err
	}
	if classifySource(p.input, len(storage) != 0) != sourceOrdinary {
		return nil, fmt.Errorf("package bundle requires ordinary source")
	}
	s, err := NewSession(cfg)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	var keys []packagecache.Key
	s.collectKeys = func(owners []hir.PackageID, byOwner map[hir.PackageID]packagecache.Key) {
		for _, id := range owners {
			keys = append(keys, byOwner[id])
		}
	}
	r, err := s.checkContext(ctx, w, &p.input)
	if err != nil {
		return nil, err
	}
	if !r.Compiler.Verified || len(keys) == 0 || len(keys) != r.Cache.Packages ||
		importing && r.Cache.Outcome != OutcomeAllHit || !importing && r.Cache.Stored != len(keys) {
		return nil, fmt.Errorf("cannot verify complete package bundle against workspace")
	}
	return keys, nil
}
