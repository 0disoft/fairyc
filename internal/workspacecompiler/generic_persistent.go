package workspacecompiler

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/genericplan"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/inlinebody"
	"github.com/0disoft/fairyc/internal/packageartifact"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
)

func (session *GenericSession) checkGenericPersistent(ctx context.Context, analysis compiler.GenericAnalysis, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, owners []hir.PackageID, keys map[hir.PackageID]packagecache.GenericKey, inputs map[hir.PackageID]packagecache.GenericInputs, report Report, capabilities admission.Capabilities, sources func() templateSources) (Result, error) {
	partial := session.keys.reusePartial && reusableModules(analysis.Analysis.Semantic.HIR)
	lookupOwners, publishOwners, err := persistentLookupOwners(ctx, owners, keys, session.stableCache.MayContain, session.keys.skipIncomplete && !partial, &report)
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
		if err := report.observeLookup(lookup.Status); err != nil {
			return Result{}, err
		}
		if lookup.Status == packageartifact.LookupHit {
			artifacts = append(artifacts, lookup.Artifact)
			hits = append(hits, lookup)
		}
	}
	functions := specializedFunctions(analysis)
	if len(hits) == len(owners) && !partial {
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
			report.recordSpecializations(functions, nil, true)
			return Result{Compiler: compiler.Result{Semantic: analysis.Analysis.Semantic, MIR: program, Verified: true, GenericProvenance: analysis.Analysis.GenericProvenance}, Cache: report}, nil
		}
		report.ReassemblyFallback = true
	}
	var compiled compiler.Result
	var live map[hir.SymbolID]*hir.Function
	projections := map[hir.PackageID]map[string]packagecache.Key{}
	if partial {
		live = liveFunctions(analysis.Analysis.Semantic.HIR)
		var retained []packageartifact.PartialBodies
		var missing []hir.PackageID
		reused := map[string]bool{}
		var scoped templateSources
		if len(hits) < len(owners) && len(functions) > 0 && capabilities == (admission.Capabilities{}) {
			scoped = sources()
		}
		for i, id := range lookupOwners {
			if report.Rejected == 0 && lookups[i].Status == packageartifact.LookupHit {
				retained = append(retained, lookups[i].Retain(id))
				for spec := range functions[id] {
					reused[string(spec)] = true
				}
				continue
			}
			missing = append(missing, id)
			input := inputs[id]
			if len(input.Specializations) == 0 {
				continue
			}
			// Exclude sibling requests but retain interface and toolchain
			// inputs. Compute one prefix per defining import closure.
			input.Specializations = nil
			prefix, e := packagecache.ComputeGeneric(input)
			if e != nil {
				return Result{}, e
			}
			prefixes := map[packagecontent.Digest]string{}
			projections[id] = map[string]packagecache.Key{}
			for _, spec := range analysis.Specializations[id] {
				if ctx.Err() != nil {
					return Result{}, ctx.Err()
				}
				name := functions[id][spec]
				if name == "" {
					continue
				}
				scope := "fairyc.specialization-mir/1:" + prefix.String()
				if digest, ok := scoped[id][name]; ok {
					var found bool
					scope, found = prefixes[digest]
					if !found {
						projected := input
						projected.Base.Package = packagegraph.InstanceID(coordinates[id])
						projected.Base.Source = digest
						local, err := packagecache.ComputeGeneric(projected)
						if err != nil {
							return Result{}, err
						}
						scope = "fairyc.specialization-mir/2:" + local.String()
						prefixes[digest] = scope
					}
				}
				key := sha256.Sum256([]byte(scope + ":" + string(spec)))
				projections[id][name] = key
				if report.Rejected != 0 {
					continue
				}
				if group, ok := session.stableCache.Specialization(ctx, key, analysis.Interfaces[id], id, name); ok {
					retained = append(retained, group)
					reused[string(spec)] = true
				}
			}
		}
		if len(retained) > 0 {
			compiled, err = verifyRetained(ctx, analysis.Analysis, retained, coordinates, capabilities, &report)
			if err != nil {
				return Result{}, err
			}
			if compiled.Verified {
				// Keep immutable records that supplied valid bodies. A later
				// instantiation set can have a different declaration context.
				for id, group := range functions {
					for spec, name := range group {
						if reused[string(spec)] {
							delete(projections[id], name)
						}
					}
				}
				report.recordSpecializations(functions, reused, false)
				if len(missing) == 0 {
					report.Outcome = OutcomeAllHit
					return Result{Compiler: compiled, Cache: report}, nil
				}
				publishOwners = missing
				report.Outcome = OutcomePartialHit
			}
		}
	}
	if !compiled.Verified {
		compiled, err = session.lower(ctx, analysis.Analysis, capabilities)
	}
	if err != nil {
		return Result{}, err
	}
	if !compiled.Verified {
		return Result{Compiler: compiled, Cache: report}, nil
	}
	report.Lowered = true
	if report.Specializations == nil {
		report.recordSpecializations(functions, nil, false)
	}
	batch := session.stableCache.BeginBatch()
	defer batch.Close()
	err = session.artifacts.visit(ctx, compiled.MIR, identities, coordinates, publishOwners, func(artifact packageartifact.Artifact) error {
		key, found := keys[artifact.PackageID]
		if !found {
			return fmt.Errorf("generic persistent artifact has no current key")
		}
		return report.observeStore(artifact.PackageID, batch.PutWithSpecializations(key, analysis.Interfaces[artifact.PackageID], artifact, live, projections[artifact.PackageID]))
	})
	if err != nil {
		return Result{}, err
	}
	report.finishPublication(batch.Close())
	return Result{Compiler: compiled, Cache: report}, nil
}

// Only generated functions have independent bodies. Aggregate type instances
// participate through their defining interfaces and the live MIR context.
type specializationIndex map[hir.PackageID]map[genericplan.SpecializationID]string

func specializedFunctions(analysis compiler.GenericAnalysis) specializationIndex {
	generated := map[string]genericplan.SpecializationID{}
	for _, origin := range analysis.Analysis.GenericProvenance.Specializations() {
		generated[origin.GeneratedName] = origin.Specialization
	}
	result := specializationIndex{}
	for _, m := range analysis.Analysis.Semantic.HIR.Modules {
		for i := range m.Functions {
			name := m.Functions[i].Name
			if spec, ok := generated[name]; ok {
				if result[m.Package] == nil {
					result[m.Package] = map[genericplan.SpecializationID]string{}
				}
				result[m.Package][spec] = name
			}
		}
	}
	return result
}

func (r *Report) recordSpecializations(functions specializationIndex, reused map[string]bool, all bool) {
	r.Specializations = map[string]string{}
	for _, group := range functions {
		for spec := range group {
			id := string(spec)
			if all || reused[id] {
				r.Specializations[id] = "reused"
				r.SpecializationsReused++
			} else {
				r.Specializations[id] = "lowered"
				r.SpecializationsLowered++
			}
		}
	}
}
