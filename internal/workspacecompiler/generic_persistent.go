package workspacecompiler

import (
	"context"
	"errors"
	"fmt"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/inlinebody"
	"github.com/0disoft/fairyc/internal/packageartifact"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/packagegraph"
)

func (session *GenericSession) checkGenericPersistent(ctx context.Context, analysis compiler.GenericAnalysis, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, owners []hir.PackageID, keys map[hir.PackageID]packagecache.GenericKey, report Report, capabilities admission.Capabilities) (Result, error) {
	lookupOwners, publishOwners, err := persistentLookupOwners(ctx, owners, keys, session.stableCache.MayContain, session.keys.skipIncomplete, &report)
	if err != nil {
		return Result{}, err
	}
	lookups, err := readPersistentLookups(ctx, lookupOwners, func(id hir.PackageID) packageartifact.GenericStableLookup {
		return session.stableCache.GetContext(ctx, keys[id], analysis.Interfaces[id], identities[id], coordinates[id])
	})
	if err != nil {
		return Result{}, err
	}
	var artifacts []packageartifact.StableArtifact
	var hits []packageartifact.GenericStableLookup
	for _, lookup := range lookups {
		switch lookup.Status {
		case packageartifact.LookupHit:
			report.Hits++
			artifacts = append(artifacts, lookup.Artifact)
			hits = append(hits, lookup)
		case packageartifact.LookupMiss:
			report.Misses++
		case packageartifact.LookupRejected:
			report.Rejected++
		default:
			return Result{}, fmt.Errorf("unknown generic persistent lookup status")
		}
	}
	if len(hits) == len(owners) {
		functionCount := uint64(0)
		maxSymbols := uint64(^uint(0) >> 1)
		for _, artifact := range artifacts {
			if uint64(len(artifact.Functions)) >= maxSymbols-functionCount {
				return Result{}, fmt.Errorf("generic persistent function namespace overflows")
			}
			functionCount += uint64(len(artifact.Functions))
		}
		program, err := session.artifacts.rebind(artifacts, coordinates, 1, hir.SymbolID(functionCount)+1, 1)
		if err == nil {
			err = inlinebody.VerifyProgram(analysis.Analysis.Semantic.HIR, program)
			if err != nil {
				for _, hit := range hits {
					hit.Discard()
				}
			}
		}
		if err == nil {
			report.Outcome = OutcomeAllHit
			return Result{Compiler: compiler.Result{Semantic: analysis.Analysis.Semantic, MIR: program, Verified: true, GenericProvenance: analysis.Analysis.GenericProvenance}, Cache: report}, nil
		}
		report.ReassemblyFallback = true
	}
	compiled, err := session.lower(ctx, analysis.Analysis, capabilities)
	if err != nil {
		return Result{}, err
	}
	if !compiled.Verified {
		return Result{Compiler: compiled, Cache: report}, nil
	}
	report.Lowered = true
	batch := session.stableCache.BeginBatch()
	defer batch.Close()
	err = session.artifacts.visit(ctx, compiled.MIR, identities, coordinates, publishOwners, func(artifact packageartifact.Artifact) error {
		key, found := keys[artifact.PackageID]
		if !found {
			return fmt.Errorf("generic persistent artifact has no current key")
		}
		if err := batch.Put(key, analysis.Interfaces[artifact.PackageID], artifact); err != nil {
			if errors.Is(err, packageartifact.ErrStableArtifactTooLarge) || errors.Is(err, packageartifact.ErrContextArtifactTooLarge) || errors.Is(err, packageartifact.ErrBodyArtifactTooLarge) || errors.Is(err, packagecache.ErrRecordTooLarge) {
				report.StoreSkipped++
				return nil
			}
			if errors.Is(err, packageartifact.ErrStableCacheStore) {
				report.StoreFailed++
				return nil
			}
			return err
		}
		report.Stored++
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	if err := batch.Close(); err != nil {
		report.StoreFailed += report.Stored
		report.Stored = 0
	}
	return Result{Compiler: compiled, Cache: report}, nil
}
