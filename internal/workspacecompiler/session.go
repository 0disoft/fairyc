// Package workspacecompiler coordinates package-aware semantic analysis and process-local MIR reuse.
package workspacecompiler

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/contractstatemir"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/inlinebody"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/packageartifact"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const (
	OutcomeNotEligible = "not-eligible"
	OutcomeFallback    = "fallback"
	OutcomePartialHit  = "partial-hit"
	OutcomeAllHit      = "all-hit"
	StorageMemory      = "memory"
	StorageDisk        = "disk"

	compilerProcessEncoding = "fairyc.compiler-process/0:"
	compilerStableEncoding  = "fairyc.compiler-stable-package-cache/2"
	backendIdentity         = "verified-mir"
	toolchainIdentity       = "not-applicable:verified-mir"
)

const maxCompilerBuildIdentityBytes = 512

// PersistentConfiguration opts one Session into cross-process stable package-compilation reuse.
// A caller may supply the exact CompilerBuild or defer hashing its executable
// through ResolveCompilerBuild. SkipIncompleteLookups trades verified partial
// hit counts for avoiding artifact reads when the complete set cannot exist.
type PersistentConfiguration struct {
	Root                  string
	RootBoundary          *os.Root
	Limits                packagecache.DiskLimits
	CompilerBuild         string
	ResolveCompilerBuild  func() (buildidentity.Identity, error)
	SkipIncompleteLookups bool
	ReusePartial          bool
	// DeferMixedPublication admits mostly reused mixed snapshots on their second request.
	DeferMixedPublication bool
}

// Configuration supplies the explicit target, artifact bound, and exactly one cache policy.
// Persistent nil selects the bounded process-local LRU. Persistent nonnil selects the bounded disk
// store and requires Cache to remain zero so callers cannot assume an unimplemented L1/L2 policy.
type Configuration struct {
	Target           target.ID
	Cache            packagecache.Limits
	MaxArtifactBytes uint64
	Persistent       *PersistentConfiguration
}

// Report describes one cache decision without treating raw byte-store hits as executable reuse.
type Report struct {
	Outcome                string
	Storage                string
	Packages               int
	Hits                   int
	Misses                 int
	Rejected               int
	Uninspected            int
	Stored                 int
	StoreSkipped           int
	StoreFailed            int
	Lowered                bool
	ReassemblyFallback     bool
	ModulesReused          int
	ModuleReuse            *ModuleReuse      `json:"-"`
	Specializations        map[string]string `json:"-"`
	SpecializationsReused  int
	SpecializationsLowered int
}

// Result contains the unified compiler result plus the exact process-cache
// decision that produced it.
type Result struct {
	Compiler compiler.Result
	Cache    Report
}

// Session owns exactly one bounded artifact cache: either process-local MIR or stable disk package
// compilation bundles.
type Session struct {
	cache                 *packageartifact.Cache
	stableCache           *packageartifact.StableCache
	compilerBuild         string
	resolveBuild          func() (string, error)
	skipIncomplete        bool
	reusePartial          bool
	deferMixedPublication bool
	// Test-only until the mixed edit benchmark meets the latency gate.
	reuseInlineLeaves bool
	bundle            bundleHook
	bundleModules     moduleKeys
	collectKeys       func([]hir.PackageID, map[hir.PackageID]packagecache.Key)
	storage           string
	target            target.Spec
	standardLibrary   packagegraph.InstanceID
	analyze           func(context.Context, semantic.PackageInput) (compiler.Analysis, error)
	lower             func(context.Context, compiler.Analysis) (compiler.Result, error)
	restore           func(compiler.Result) (compiler.Result, error)
}

// NewSession validates every compatibility input before creating the bounded cache.
func NewSession(configuration Configuration) (*Session, error) {
	targetSpec, found := target.LookupForCheck(configuration.Target)
	if !found {
		return nil, fmt.Errorf("workspace compiler target %q is unknown", configuration.Target)
	}
	if err := target.Validate(targetSpec); err != nil {
		return nil, fmt.Errorf("workspace compiler target %q: %w", configuration.Target, err)
	}
	var processCache *packageartifact.Cache
	var stableCache *packageartifact.StableCache
	var err error
	compilerBuild := ""
	var resolveBuild func() (string, error)
	skipIncomplete := false
	storage := StorageMemory
	if configuration.Persistent == nil {
		processCache, err = packageartifact.NewCache(configuration.Cache, configuration.MaxArtifactBytes)
		if err != nil {
			return nil, err
		}
		compilerBuild = compilerProcessEncoding + processCache.Identity()
	} else {
		if configuration.Cache != (packagecache.Limits{}) {
			return nil, fmt.Errorf("workspace compiler cannot combine memory and persistent cache policies")
		}
		persistent := configuration.Persistent
		encode := func(identity string) string {
			return strings.Join([]string{compilerStableEncoding, identity, packageartifact.StableCompilationVersion,
				packageartifact.StableArtifactVersion, contractstatemir.StableStateBodyVersion, packagecache.DiskRecordVersion}, ";")
		}
		if persistent.ResolveCompilerBuild == nil {
			if persistent.CompilerBuild == "" || !utf8.ValidString(persistent.CompilerBuild) || len(persistent.CompilerBuild) > maxCompilerBuildIdentityBytes {
				return nil, fmt.Errorf("persistent cache compiler build identity must be 1..%d bytes of valid UTF-8", maxCompilerBuildIdentityBytes)
			}
			compilerBuild = encode(persistent.CompilerBuild)
		} else {
			if persistent.CompilerBuild != "" {
				return nil, fmt.Errorf("persistent cache requires one compiler build identity source")
			}
			resolveBuild = persistent.deferredBuildIdentity(encode)
		}
		if configuration.Persistent.RootBoundary == nil {
			stableCache, err = packageartifact.NewStableCache(configuration.Persistent.Root, configuration.Persistent.Limits, configuration.MaxArtifactBytes)
		} else {
			stableCache, err = packageartifact.NewStableCacheInRoot(configuration.Persistent.RootBoundary, configuration.Persistent.Root, configuration.Persistent.Limits, configuration.MaxArtifactBytes)
		}
		if err != nil {
			return nil, err
		}
		skipIncomplete = persistent.SkipIncompleteLookups
		storage = StorageDisk
	}
	standardLibrary, err := standardLibraryInstance()
	if err != nil {
		if stableCache != nil {
			_ = stableCache.Close()
		}
		return nil, err
	}
	return &Session{
		cache: processCache, stableCache: stableCache, compilerBuild: compilerBuild, storage: storage,
		resolveBuild: resolveBuild, skipIncomplete: skipIncomplete, reusePartial: configuration.Persistent != nil && configuration.Persistent.ReusePartial,
		deferMixedPublication: configuration.Persistent != nil && configuration.Persistent.DeferMixedPublication,
		target:                targetSpec, standardLibrary: standardLibrary,
		analyze: compiler.AnalyzePackagesContext,
		lower:   compiler.LowerAnalyzedContext,
	}, nil
}

// Close releases persistent filesystem resources. Process-local sessions have nothing to close.
func (session *Session) Close() error {
	if session == nil || session.stableCache == nil {
		return nil
	}
	return session.stableCache.Close()
}

// Check performs semantic analysis on every request. Persistent sessions can also lower only missing owners after verifying current signatures.
func (session *Session) Check(workspace workspaceloader.Workspace) (Result, error) {
	return session.CheckContext(context.Background(), workspace)
}

func (session *Session) CheckContext(ctx context.Context, workspace workspaceloader.Workspace) (result Result, err error) {
	return session.checkContext(ctx, workspace, nil)
}

func (session *Session) checkContext(ctx context.Context, workspace workspaceloader.Workspace, input *semantic.PackageInput) (result Result, err error) {
	if err := ctx.Err(); err != nil {
		return Result{}, &compiler.Error{Stage: compiler.StageSemantic, Cause: err}
	}
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			result, err = Result{}, &compiler.Error{Stage: compiler.StageSemantic, Cause: canceled}
		}
	}()
	if session == nil || session.cache == nil && session.stableCache == nil || session.analyze == nil || session.lower == nil {
		return Result{}, fmt.Errorf("workspace compiler session is not initialized")
	}
	if session.target.ID == target.Wasm32Emscripten {
		defer func() { bindBrowserWidth(&result, &err) }()
	}
	if input == nil {
		prepared, err := workspace.SemanticInput()
		if err != nil {
			return Result{}, err
		}
		prepared, err = selectTarget(prepared, session.target.ID)
		if err != nil {
			return Result{}, err
		}
		input = &prepared
	}
	// Legacy package artifacts cannot rebind execution profiles. Recheck
	// the selected source until their stable descriptors carry the contract.
	for _, file := range input.Files {
		if file.ExecutionContracts {
			compiled, err := checkContext(ctx, workspace, input, false)
			return Result{Compiler: compiled, Cache: Report{Outcome: OutcomeNotEligible}}, err
		}
	}
	metadata, err := workspace.SemanticPackages()
	if err != nil {
		return Result{}, err
	}
	identities, coordinates, err := packageIdentityMaps(metadata)
	if err != nil {
		return Result{}, err
	}
	analysis, err := session.analyze(ctx, *input)
	if err != nil {
		return Result{}, err
	}
	if !semanticReady(analysis.Semantic) {
		compiled, lowerErr := session.lower(ctx, analysis)
		return Result{Compiler: compiled, Cache: Report{Outcome: OutcomeNotEligible, Storage: session.storage}}, lowerErr
	}

	interfaces, err := packageInterfaces(analysis.Semantic.HIR, metadata, coordinates)
	if err != nil {
		return Result{}, err
	}
	owners := functionOwners(analysis.Semantic.HIR)
	report := Report{Outcome: OutcomeFallback, Storage: session.storage, Packages: len(owners)}
	if len(owners) == 0 {
		compiled, lowerErr := session.lower(ctx, analysis)
		report.Lowered = compiled.Verified
		return Result{Compiler: compiled, Cache: report}, lowerErr
	}
	bodies, err := contractstatemir.ComputeHIRStateBodyHashes(analysis.Semantic.HIR, owners, coordinates)
	if err != nil {
		return Result{}, fmt.Errorf("compute package contract-state body identities: %w", err)
	}
	inline, err := inlinebody.HIR(analysis.Semantic.HIR, coordinates)
	if err != nil {
		return Result{}, err
	}
	inputs, err := session.packageInputs(metadata, interfaces, bodies, owners, inline)
	if errors.Is(err, errPersistentBuildIdentity) {
		compiled, lowerErr := session.lower(ctx, analysis)
		report.Lowered = compiled.Verified
		return Result{Compiler: compiled, Cache: report}, lowerErr
	}
	if err != nil {
		return Result{}, err
	}
	keys, err := computePackageKeys(inputs, owners)
	if err != nil {
		return Result{}, err
	}
	if session.stableCache != nil {
		if session.bundle != nil {
			if err := session.bundle(".", metadata, analysis.Semantic.HIR, coordinates, interfaces, inputs, keys, nil); err != nil {
				return Result{}, err
			}
		}
		if session.collectKeys != nil {
			session.collectKeys(owners, keys)
		}
		modules := func() moduleKeys {
			if session.bundleModules != nil {
				return session.bundleModules
			}
			return identifyModules(ctx, workspace, *input, analysis.Semantic.HIR, metadata, inputs, session.reuseInlineLeaves && session.bundle == nil && session.collectKeys == nil, false)
		}
		return session.checkPersistent(ctx, analysis, identities, coordinates, interfaces, bodies, owners, keys, report, modules)
	}

	artifacts := make([]packageartifact.Artifact, 0, len(owners))
	allHit := true
	for _, packageID := range owners {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		lookup := session.cache.Get(keys[packageID], interfaces[packageID])
		switch lookup.Status {
		case packageartifact.LookupHit:
			report.Hits++
			artifacts = append(artifacts, lookup.Artifact)
		case packageartifact.LookupMiss:
			report.Misses++
			allHit = false
		case packageartifact.LookupRejected:
			report.Rejected++
			allHit = false
		default:
			return Result{}, fmt.Errorf("workspace compiler cache returned unknown status %q", lookup.Status)
		}
	}
	if allHit {
		program, reassemblyErr := packageartifact.Reassemble(artifacts)
		if reassemblyErr == nil {
			reassemblyErr = inlinebody.VerifyProgram(analysis.Semantic.HIR, program)
		}
		if reassemblyErr == nil {
			reassemblyErr = verifyClosureValueSource(ctx, analysis.Semantic.HIR, program)
		}
		if reassemblyErr == nil {
			var restored Result
			restored, reassemblyErr = resultWithCurrentState(analysis, compiler.Result{Semantic: analysis.Semantic, MIR: program, Verified: true}, report)
			if reassemblyErr == nil && session.restore != nil {
				restored.Compiler, reassemblyErr = session.restore(restored.Compiler)
			}
			if reassemblyErr == nil {
				restored.Cache.Outcome = OutcomeAllHit
				return restored, nil
			}
		}
		report.ReassemblyFallback = true
	}

	compiled, err := session.lower(ctx, analysis)
	if err != nil {
		return Result{}, err
	}
	if !compiled.Verified {
		return Result{Compiler: compiled, Cache: report}, nil
	}
	report.Lowered = true
	if err := verifyClosureValueSource(ctx, analysis.Semantic.HIR, compiled.MIR); err != nil {
		return Result{}, err
	}
	err = packageartifact.VisitSelectedContext(ctx, compiled.MIR, identities, coordinates, owners, func(artifact packageartifact.Artifact) error {
		packageID := artifact.PackageID
		if err := session.cache.Put(keys[packageID], interfaces[packageID], artifact); err != nil {
			if errors.Is(err, packageartifact.ErrProcessArtifactTooLarge) || errors.Is(err, packagecache.ErrRecordTooLarge) {
				report.StoreSkipped++
				return nil
			}
			return fmt.Errorf("store package %d MIR artifact: %w", packageID, err)
		}
		report.Stored++
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Compiler: compiled, Cache: report}, nil
}

// Stats returns the underlying verified-cache counters for measurement and diagnostics.
func (session *Session) Stats() packageartifact.CacheStats {
	if session == nil || session.cache == nil {
		return packageartifact.CacheStats{}
	}
	return session.cache.Stats()
}

// PersistentStats returns stable-disk observations when the Session selected persistent storage.
func (session *Session) PersistentStats() (packageartifact.StableCacheStats, error) {
	if session == nil || session.stableCache == nil {
		return packageartifact.StableCacheStats{}, fmt.Errorf("workspace compiler session does not use persistent cache storage")
	}
	return session.stableCache.Stats()
}

func (session *Session) checkPersistent(ctx context.Context, analysis compiler.Analysis, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, interfaces map[hir.PackageID]moduleinterface.Hash, bodies map[hir.PackageID]contractstatemir.StateBodyHash, owners []hir.PackageID, keys map[hir.PackageID]packagecache.Key, report Report, modules func() moduleKeys) (Result, error) {
	lookupOwners, publishOwners, err := persistentLookupOwners(ctx, owners, keys, session.stableCache.MayContain, session.skipIncomplete && !session.reusePartial, &report)
	if err != nil {
		return Result{}, err
	}
	for _, packageID := range lookupOwners {
		if _, found := identities[packageID]; !found {
			return Result{}, fmt.Errorf("function-owning package %d has no stable package identity", packageID)
		}
		if bodies[packageID] == (contractstatemir.StateBodyHash{}) {
			return Result{}, fmt.Errorf("function-owning package %d has no contract-state body identity", packageID)
		}
	}
	lookups, err := readPersistentLookups(ctx, lookupOwners, func(packageID hir.PackageID) packageartifact.StableLookup {
		return session.stableCache.GetContext(ctx, keys[packageID], interfaces[packageID], identities[packageID], bodies[packageID])
	})
	if err != nil {
		return Result{}, err
	}
	hits := make([]packageartifact.StableLookup, 0, len(lookups))
	for _, lookup := range lookups {
		if err := report.observeLookup(lookup.Status); err != nil {
			return Result{}, err
		}
		if lookup.Status == packageartifact.LookupHit {
			hits = append(hits, lookup)
		}
	}
	liveHIR := analysis.Semantic.HIR
	useBodies := session.reusePartial && session.restore == nil && len(liveHIR.StateLayouts)+len(liveHIR.StateTransactions) == 0
	modulesOnly := useBodies && !reusableModules(liveHIR)
	// Whole inline hits must restore the live declaration and local order.
	// Generic, closure and transfer paths keep their dedicated reassembly.
	if modulesOnly && len(hits) == len(owners) && session.bundle == nil && session.collectKeys == nil && !hasClosureTargets(liveHIR) {
		modulesOnly = false
	}
	if len(hits) == len(owners) && (!useBodies || modulesOnly) {
		program, stateTransactions, reassemblyErr := rebindPersistentCompilations(
			hits, analysis.Semantic.HIR, coordinates, bodies, owners,
		)
		compiled := compiler.Result{
			Semantic: analysis.Semantic, MIR: program,
			StateTransactions: stateTransactions, Verified: true,
		}
		if reassemblyErr == nil {
			reassemblyErr = inlinebody.VerifyProgram(analysis.Semantic.HIR, program)
			if reassemblyErr == nil {
				reassemblyErr = verifyClosureValueSource(ctx, analysis.Semantic.HIR, program)
			}
			if reassemblyErr == nil && session.restore != nil {
				compiled, reassemblyErr = session.restore(compiled)
			}
			if reassemblyErr != nil {
				// Remove exactly the observed rejected generations before publishing repairs.
				// Otherwise old and repaired bytes conflict under the same immutable disk key.
				for _, hit := range hits {
					hit.Discard()
				}
			}
		}
		if reassemblyErr == nil {
			report.Outcome = OutcomeAllHit
			report.recordModules(liveHIR, nil, nil, nil)
			return Result{
				Compiler: compiled,
				Cache:    report,
			}, nil
		}
		report.ReassemblyFallback = true
	}
	var compiled compiler.Result
	var moduleIDs moduleKeys
	whole := map[hir.PackageID]bool{}
	if useBodies && report.Rejected == 0 && (!modulesOnly || len(hits) < len(owners)) {
		if len(hits) < len(owners) {
			moduleIDs = modules()
		}
		var retained []packageartifact.PartialBodies
		var missing []hir.PackageID
		var reused []ModuleSource
		for i, lookup := range lookups {
			owner := lookupOwners[i]
			if lookup.Status == packageartifact.LookupHit {
				if !modulesOnly {
					whole[owner] = true
					retained = append(retained, lookup.Retain(owner, coordinates[owner]))
					continue
				}
			} else {
				missing = append(missing, owner)
			}
			paths := slices.Sorted(maps.Keys(moduleIDs[owner]))
			groups, err := readPersistentLookups(ctx, paths, func(path string) *packageartifact.PartialBodies {
				group, ok := session.stableCache.Module(ctx, moduleIDs[owner][path], interfaces[owner], owner, path, session.reuseInlineLeaves)
				if !ok {
					return nil
				}
				return &group
			})
			if err != nil {
				return Result{}, err
			}
			for j, group := range groups {
				if group != nil {
					retained = append(retained, *group)
					reused = append(reused, ModuleSource{owner, paths[j]})
				}
			}
		}
		if len(retained) > 0 {
			candidate, e := verifyRetained(ctx, analysis, retained, coordinates, admission.Capabilities{}, &report)
			if e != nil {
				return Result{}, e
			}
			if candidate.Verified {
				if len(hits) == len(owners) {
					report.Outcome = OutcomeAllHit
					report.recordModules(liveHIR, nil, nil, nil)
					return Result{Compiler: candidate, Cache: report}, nil
				}
				compiled = candidate
				publishOwners = missing
				report.Outcome = OutcomePartialHit
				report.ModulesReused = len(reused)
				report.recordModules(liveHIR, whole, moduleIDs, reused)
				// Keep verified immutable projections. Publishing again could
				// create a conflicting generation with a different context.
				for _, hit := range reused {
					delete(moduleIDs[hit.Package], hit.Path)
				}
			}
		}
	}
	if !compiled.Verified {
		compiled, err = session.lower(ctx, analysis)
		if err != nil {
			return Result{}, err
		}
		if !compiled.Verified {
			return Result{Compiler: compiled, Cache: report}, nil
		}
	}
	if report.ModuleReuse == nil {
		report.recordModules(liveHIR, nil, moduleIDs, nil)
	}
	report.Lowered = true
	if err := verifyClosureValueSource(ctx, analysis.Semantic.HIR, compiled.MIR); err != nil {
		return Result{}, err
	}
	// In mixed single-package edit loops a new full record would serialize
	// the same verified consumers on every keystroke. Admit the complete
	// snapshot on its second request. Export and restore always stay eager.
	if modulesOnly && session.deferMixedPublication && session.bundle == nil && session.collectKeys == nil &&
		len(owners) == 1 && report.ModulesReused*2 > len(liveHIR.Modules) &&
		session.stableCache.FirstPartialEdit(keys[owners[0]], interfaces[owners[0]]) {
		return Result{Compiler: compiled, Cache: report}, nil
	}
	stateBodies, err := contractstatemir.DescribeStableHIRStateBodies(analysis.Semantic.HIR, owners, coordinates)
	if err != nil {
		return Result{}, fmt.Errorf("describe stable package contract-state bodies: %w", err)
	}
	var live map[hir.SymbolID]*hir.Function
	if session.reusePartial || session.collectKeys != nil {
		live = liveFunctions(analysis.Semantic.HIR)
	}
	batch := session.stableCache.BeginBatch()
	defer batch.Close() // Early errors/cancellation still collect published generations.
	if publishOwners != nil {
		owners = publishOwners
	}
	err = packageartifact.VisitSelectedContext(ctx, compiled.MIR, identities, coordinates, owners, func(artifact packageartifact.Artifact) error {
		packageID := artifact.PackageID
		stateBody, found := stateBodies[packageID]
		if !found || stateBody.Hash != bodies[packageID] {
			return fmt.Errorf("stable contract-state body for package %d does not match the cache-key identity", packageID)
		}
		return report.observeStore(artifact.PackageID, batch.PutWithModules(keys[packageID], interfaces[packageID], artifact, stateBody, moduleIDs[packageID], live))
	})
	if err != nil {
		return Result{}, err
	}
	report.finishPublication(batch.Close())
	return Result{Compiler: compiled, Cache: report}, nil
}

func rebindPersistentCompilations(hits []packageartifact.StableLookup, input hir.Package, coordinates map[hir.PackageID]packagegraph.CoordinateID, bodies map[hir.PackageID]contractstatemir.StateBodyHash, owners []hir.PackageID) (mir.Program, []contractstatemir.LoweredTransaction, error) {
	reassembled, err := packageartifact.RebindStableLookups(hits, coordinates)
	if err != nil {
		return mir.Program{}, nil, err
	}
	stateByCoordinate := make(map[packagegraph.CoordinateID]packageartifact.StableLookup, len(hits))
	for _, lookup := range hits {
		stateByCoordinate[lookup.Coordinate()] = lookup
	}
	symbolsByCoordinate := make(map[packagegraph.CoordinateID]map[string]hir.SymbolID, len(hits))
	for _, binding := range reassembled.Functions {
		symbols := symbolsByCoordinate[binding.Package]
		if symbols == nil {
			symbols = make(map[string]hir.SymbolID)
			symbolsByCoordinate[binding.Package] = symbols
		}
		if _, duplicate := symbols[binding.Name]; duplicate {
			return mir.Program{}, nil, fmt.Errorf("stable package %s has multiple MIR functions named %q", binding.Package, binding.Name)
		}
		symbols[binding.Name] = binding.Symbol
	}
	transactions := make([]contractstatemir.LoweredTransaction, 0)
	for _, packageID := range owners {
		coordinate, found := coordinates[packageID]
		if !found || coordinate == (packagegraph.CoordinateID{}) {
			return mir.Program{}, nil, fmt.Errorf("function-owning package %d has no stable package coordinate", packageID)
		}
		stateBody, found := stateByCoordinate[coordinate]
		if !found {
			return mir.Program{}, nil, fmt.Errorf("function-owning package %d has no cached contract-state body", packageID)
		}
		expected, found := bodies[packageID]
		if !found || expected == (contractstatemir.StateBodyHash{}) {
			return mir.Program{}, nil, fmt.Errorf("function-owning package %d has no expected contract-state body identity", packageID)
		}
		rebound, err := stateBody.RebindStateBody(
			expected, input, packageID, coordinates, symbolsByCoordinate[coordinate],
		)
		if err != nil {
			return mir.Program{}, nil, fmt.Errorf("rebind package %d cached contract-state body: %w", packageID, err)
		}
		transactions = append(transactions, rebound.Transactions...)
	}
	return reassembled.MIR, transactions, nil
}

func resultWithCurrentState(analysis compiler.Analysis, compiled compiler.Result, report Report) (Result, error) {
	transactions, err := contractstatemir.LowerHIRTransactions(analysis.Semantic.HIR)
	if err != nil {
		return Result{}, fmt.Errorf("lower current HIR contract-state transactions: %w", err)
	}
	compiled.StateTransactions = transactions
	return Result{Compiler: compiled, Cache: report}, nil
}

func (session *Session) packageKeys(metadata []workspaceloader.SemanticPackage, interfaces map[hir.PackageID]moduleinterface.Hash, bodies map[hir.PackageID]contractstatemir.StateBodyHash, owners []hir.PackageID, inline ...map[hir.PackageID]inlinebody.Hash) (map[hir.PackageID]packagecache.Key, error) {
	inputs, err := session.packageInputs(metadata, interfaces, bodies, owners, inline...)
	if err != nil {
		return nil, err
	}
	return computePackageKeys(inputs, owners)
}

func computePackageKeys(inputs map[hir.PackageID]packagecache.Inputs, owners []hir.PackageID) (map[hir.PackageID]packagecache.Key, error) {
	result := make(map[hir.PackageID]packagecache.Key, len(owners))
	for _, packageID := range owners {
		key, err := packagecache.Compute(inputs[packageID])
		if err != nil {
			return nil, fmt.Errorf("compute cache key for package %d: %w", packageID, err)
		}
		result[packageID] = key
	}
	return result, nil
}

func (session *Session) packageInputs(metadata []workspaceloader.SemanticPackage, interfaces map[hir.PackageID]moduleinterface.Hash, bodies map[hir.PackageID]contractstatemir.StateBodyHash, owners []hir.PackageID, inline ...map[hir.PackageID]inlinebody.Hash) (map[hir.PackageID]packagecache.Inputs, error) {
	compilerBuild := session.compilerBuild
	if session.resolveBuild != nil {
		var err error
		compilerBuild, err = session.resolveBuild()
		if err != nil {
			return nil, err
		}
	}
	byID := make(map[hir.PackageID]workspaceloader.SemanticPackage, len(metadata))
	language := sdkstdlib.LanguageRevision
	standardLibrary, runtimeABI := session.standardLibrary, sdkstdlib.RuntimeABI
	for _, loaded := range metadata {
		byID[loaded.ID] = loaded
		if loaded.Role == packagegraph.RoleRoot && loaded.Language != "" {
			language = loaded.Language
		}
		if loaded.Role == packagegraph.RoleStandardLibrary {
			standardLibrary, runtimeABI = loaded.Instance, loaded.RuntimeABI
			var sdkErr error
			standardLibrary, sdkErr = sdkstdlib.CompilationInstance(standardLibrary, loaded.Version, session.target.ID)
			if sdkErr != nil {
				return nil, sdkErr
			}
		}
	}
	base := packagecache.Inputs{
		CompilerBuild: compilerBuild, LanguageRevision: language, MIRVersion: mircodec.MIRVersion,
		TargetSchema: session.target.SchemaVersion, ABIProfile: abiProfile(session.target),
		ToolchainFingerprint: toolchainIdentity, Backend: backendIdentity,
		RuntimeABI: runtimeABI, StandardLibrary: standardLibrary,
	}
	result := make(map[hir.PackageID]packagecache.Inputs, len(owners))
	for _, packageID := range owners {
		loaded, found := byID[packageID]
		if !found {
			return nil, fmt.Errorf("function-owning package %d has no workspace metadata", packageID)
		}
		currentInterface, found := interfaces[packageID]
		if !found {
			return nil, fmt.Errorf("function-owning package %d has no public interface", packageID)
		}
		currentBody, found := bodies[packageID]
		if !found || currentBody == (contractstatemir.StateBodyHash{}) {
			return nil, fmt.Errorf("function-owning package %d has no contract-state body identity", packageID)
		}
		dependencies := make([]packagecache.Dependency, 0, len(loaded.Dependencies))
		for _, dependencyID := range loaded.Dependencies {
			dependency, found := byID[dependencyID]
			if !found {
				return nil, fmt.Errorf("package %d dependency %d has no workspace metadata", packageID, dependencyID)
			}
			interfaceHash, found := interfaces[dependencyID]
			if !found {
				return nil, fmt.Errorf("package %d dependency %d has no public interface", packageID, dependencyID)
			}
			binding := packagecache.Dependency{Coordinate: dependency.Coordinate, Interface: interfaceHash}
			if len(inline) != 0 {
				binding.InlineBodies = inline[0][dependencyID]
			}
			dependencies = append(dependencies, binding)
		}
		dependencies, err := packagecache.CanonicalizeDependencies(dependencies)
		if err != nil {
			return nil, err
		}
		input := base
		input.Package, input.Source = loaded.Instance, loaded.Source
		input.CurrentInterface, input.CurrentBody = currentInterface, currentBody
		input.Dependencies, input.Features = dependencies, slices.Clone(loaded.Features)
		if len(inline) != 0 {
			input.InlineBodies = inline[0][packageID]
		}
		result[packageID] = input
	}
	return result, nil
}

func packageInterfaces(value hir.Package, metadata []workspaceloader.SemanticPackage, coordinates map[hir.PackageID]packagegraph.CoordinateID) (map[hir.PackageID]moduleinterface.Hash, error) {
	packageIDs := make([]hir.PackageID, 0, len(metadata))
	for _, loaded := range metadata {
		packageIDs = append(packageIDs, loaded.ID)
	}
	return moduleinterface.ComputePackages(value, packageIDs, coordinates)
}

func functionOwners(value hir.Package) []hir.PackageID {
	set := make(map[hir.PackageID]struct{})
	for _, module := range value.Modules {
		if len(module.Functions) != 0 {
			set[module.Package] = struct{}{}
		}
	}
	result := make([]hir.PackageID, 0, len(set))
	for packageID := range set {
		result = append(result, packageID)
	}
	slices.Sort(result)
	return result
}

func semanticReady(result semantic.Result) bool {
	return result.CompletedThrough == semantic.PhaseFlow && result.FailedPhase == semantic.PhaseNone &&
		len(result.Diagnostics) == 0 && len(result.Unsupported) == 0
}

func standardLibraryInstance() (packagegraph.InstanceID, error) {
	sourceIdentity, err := sdkstdlib.BundledSourceIdentity()
	if err != nil {
		return packagegraph.InstanceID{}, fmt.Errorf("load bundled standard library identity: %w", err)
	}
	identity, err := packagegraph.ComputeInstanceID(packagegraph.Identity{
		PackageUID: sdkstdlib.PackageUID, SourceIdentity: sourceIdentity,
		VersionIdentity: sdkstdlib.Version, Features: []string{},
	})
	if err != nil {
		return packagegraph.InstanceID{}, fmt.Errorf("compute bundled standard library identity: %w", err)
	}
	return identity, nil
}

func abiProfile(spec target.Spec) string {
	return strings.Join([]string{
		"fairyc.target-abi-profile/0", string(spec.ID), spec.DataModel, spec.CallingConvention,
		spec.AggregateLayout, spec.ReturnClassifier, spec.ObjectFormat, spec.UnwindModel,
	}, ";")
}

func liveFunctions(input hir.Package) map[hir.SymbolID]*hir.Function {
	live := map[hir.SymbolID]*hir.Function{}
	for _, m := range input.Modules {
		for i := range m.Functions {
			f := &m.Functions[i]
			live[f.Symbol] = f
		}
	}
	return live
}

// A disk hit is only a candidate. Both cache families rebind to current
// declarations, lower missing bodies and verify the combined program.
func verifyRetained(ctx context.Context, analysis compiler.Analysis, retained []packageartifact.PartialBodies, coordinates map[hir.PackageID]packagegraph.CoordinateID, capabilities admission.Capabilities, report *Report) (compiler.Result, error) {
	live := analysis.Semantic.HIR
	candidate, err := compiler.LowerReusingWithCapabilitiesContext(ctx, analysis, capabilities, packageartifact.ReuseBodies(ctx, live, retained, coordinates))
	if err == nil && candidate.Verified && inlinebody.VerifyProgram(live, candidate.MIR) == nil && verifyClosureValueSource(ctx, live, candidate.MIR) == nil {
		return candidate, nil
	}
	if ctx.Err() != nil {
		return compiler.Result{}, ctx.Err()
	}
	for _, group := range retained {
		group.Discard()
	}
	report.ReassemblyFallback = true
	return compiler.Result{}, nil
}

func (r *Report) observeLookup(status string) error {
	switch status {
	case packageartifact.LookupHit:
		r.Hits++
	case packageartifact.LookupMiss:
		r.Misses++
	case packageartifact.LookupRejected:
		r.Rejected++
	default:
		return fmt.Errorf("unknown persistent lookup status %q", status)
	}
	return nil
}

func (r *Report) observeStore(id hir.PackageID, err error) error {
	switch {
	case err == nil:
		r.Stored++
	case errors.Is(err, packageartifact.ErrStableCompilationTooLarge), errors.Is(err, packageartifact.ErrStableArtifactTooLarge), errors.Is(err, packageartifact.ErrContextArtifactTooLarge), errors.Is(err, packageartifact.ErrBodyArtifactTooLarge), errors.Is(err, contractstatemir.ErrStableStateBodyTooLarge), errors.Is(err, packagecache.ErrRecordTooLarge):
		r.StoreSkipped++
	case errors.Is(err, packageartifact.ErrStableCacheStore):
		r.StoreFailed++
	default:
		return fmt.Errorf("store package %d stable compilation artifact: %w", id, err)
	}
	return nil
}

// Uncollected publications cannot be counted as successful cache stores.
func (r *Report) finishPublication(err error) {
	if err != nil {
		r.StoreFailed += r.Stored
		r.Stored = 0
	}
}
