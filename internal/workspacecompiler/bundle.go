package workspacecompiler

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/genericplan"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/packagegraph"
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

// BundlePlan is derived before disk lookup, exclusively from checked local
// declarations. A signer cannot select the namespace, addresses or owners.
type BundlePlan struct {
	Namespace string          `json:"namespace"`
	ABI       string          `json:"abi"`
	SDK       string          `json:"sdk_instance"`
	Runtime   string          `json:"runtime"`
	Language  string          `json:"language"`
	Packages  []BundlePackage `json:"packages"`
}
type BundleModule struct {
	Path string           `json:"path"`
	Key  packagecache.Key `json:"key"`
}
type BundlePackage struct {
	UID             string                         `json:"uid"`
	Coordinate      string                         `json:"coordinate"`
	Source          string                         `json:"source"`
	Dependencies    []string                       `json:"dependencies"`
	Interface       string                         `json:"interface"`
	Generic         string                         `json:"generic_interface,omitempty"`
	Ownership       []BundleContract               `json:"ownership,omitempty"`
	Specializations []genericplan.SpecializationID `json:"specializations,omitempty"`
	SourceOnly      bool                           `json:"source_only,omitempty"`
	Modules         []BundleModule                 `json:"modules,omitempty"`
	Key             *packagecache.Key              `json:"key,omitempty"`
}
type BundleContract struct {
	Symbol    string `json:"symbol"`
	Ownership string `json:"ffi,omitempty"`
	Origin    string `json:"origin,omitempty"`
}

type bundleHook func(string, []workspaceloader.SemanticPackage, hir.Package, map[hir.PackageID]packagegraph.CoordinateID, map[hir.PackageID]moduleinterface.Hash, map[hir.PackageID]packagecache.Inputs, map[hir.PackageID]packagecache.Key, *compiler.GenericAnalysis) error

// CheckBundleV2 runs the normal source session against an isolated directory.
// stage can seed exact records only after current keys have been calculated.
func CheckBundleV2(ctx context.Context, w workspaceloader.Workspace, cfg Configuration, stage func(BundlePlan) error) (Result, error) {
	return checkBundleV2(ctx, w, cfg, stage, false)
}

// CheckMixedBundleV2 exchanges independent projections only, never package hits.
func CheckMixedBundleV2(ctx context.Context, w workspaceloader.Workspace, cfg Configuration, stage func(BundlePlan) error) (Result, error) {
	return checkBundleV2(ctx, w, cfg, stage, true)
}

func checkBundleV2(ctx context.Context, w workspaceloader.Workspace, cfg Configuration, stage func(BundlePlan) error, mixed bool) (Result, error) {
	p, err := Prepare(w)
	if err != nil {
		return Result{}, err
	}
	storage, err := w.SDKStorageOwners()
	if err != nil {
		return Result{}, err
	}
	if cfg.Persistent == nil || !cfg.Persistent.ReusePartial || stage == nil {
		return Result{}, fmt.Errorf("bundle requires a staging cache")
	}
	var ordinary *Session
	hook := func(ns string, meta []workspaceloader.SemanticPackage, live hir.Package, coords map[hir.PackageID]packagegraph.CoordinateID, interfaces map[hir.PackageID]moduleinterface.Hash, inputs map[hir.PackageID]packagecache.Inputs, keys map[hir.PackageID]packagecache.Key, generic *compiler.GenericAnalysis) error {
		if len(meta) > 256 || (!mixed && !reusableModules(live)) {
			return fmt.Errorf("workspace exceeds bundle limits or requires full lowering")
		}
		plan := BundlePlan{Namespace: ns}
		if mixed {
			if ordinary == nil || !mixedInlineWorkspace(live) {
				return fmt.Errorf("mixed module transfer requires ordinary inline sources without state or closures")
			}
			ordinary.bundleModules = identifyModules(ctx, w, p.input, live, meta, inputs, false, true)
			if ordinary.bundleModules == nil {
				return fmt.Errorf("cannot establish independent module graph")
			}
			count := len(keys)
			for _, files := range ordinary.bundleModules {
				count += len(files)
			}
			if count > 256 {
				return fmt.Errorf("mixed bundle exceeds 256 staging records")
			}
		}
		for _, pkg := range meta {
			if err := ctx.Err(); err != nil {
				return err
			}
			id := pkg.ID
			item := BundlePackage{UID: pkg.PackageUID, Coordinate: pkg.Coordinate.String(), Source: pkg.Source.String(), Interface: interfaces[id].String(), Dependencies: []string{}}
			for _, dep := range pkg.Dependencies {
				item.Dependencies = append(item.Dependencies, coords[dep].String())
			}
			if key, ok := keys[id]; ok {
				item.Key = &key
				if mixed {
					item.SourceOnly = true
					files := ordinary.bundleModules[id]
					for _, path := range slices.Sorted(maps.Keys(files)) {
						item.Modules = append(item.Modules, BundleModule{path, files[path]})
					}
				}
				base := inputs[id]
				plan.ABI, plan.SDK, plan.Language, plan.Runtime = base.ABIProfile, base.StandardLibrary.String(), base.LanguageRevision, base.RuntimeABI
			}
			if generic != nil {
				item.Generic = generic.Interfaces[id].String()
				item.Specializations = generic.Specializations[id]
			}
			descriptor, err := moduleinterface.Extract(live, id, coords)
			if err != nil {
				return err
			}
			for _, m := range descriptor.Modules {
				for _, entry := range m.Items {
					if entry.Ownership != "" || entry.BorrowOrigin != "" {
						item.Ownership = append(item.Ownership, BundleContract{m.Path + "::" + entry.Name, entry.Ownership, entry.BorrowOrigin})
					}
				}
			}
			plan.Packages = append(plan.Packages, item)
		}
		return stage(plan)
	}
	var r Result
	switch mode := classifySource(p.input, len(storage) != 0); mode {
	case sourceOrdinary:
		s, e := NewSession(cfg)
		if e != nil {
			return Result{}, e
		}
		defer s.Close()
		ordinary = s
		s.bundle = hook
		r, err = s.checkContext(ctx, w, &p.input)
	case sourceGeneric, sourceSDKStorage:
		caps := admission.Capabilities{}
		if mode == sourceSDKStorage {
			caps = sdkStorageCapabilities()
		}
		s, e := NewGenericSessionWithCapabilities(cfg, genericplan.DefaultPlanLimits(), caps)
		if e != nil {
			return Result{}, e
		}
		defer s.Close()
		s.keys.bundle = hook
		r, err = s.checkContext(ctx, w, &p.input)
	default:
		return Result{}, fmt.Errorf("unsupported bundle source family")
	}
	if err != nil {
		return Result{}, err
	}
	if !r.Compiler.Verified || r.Cache.Packages == 0 || r.Cache.Rejected != 0 || r.Cache.ReassemblyFallback || r.Cache.Stored+r.Cache.Hits+r.Cache.StoreSkipped != r.Cache.Packages {
		return Result{}, fmt.Errorf("bundle compilation or reassembly did not verify (verified=%t, owners=%d, hits=%d, rejected=%d, stored=%d, skipped=%d, failures=%d)", r.Compiler.Verified, r.Cache.Packages, r.Cache.Hits, r.Cache.Rejected, r.Cache.Stored, r.Cache.StoreSkipped, r.Cache.StoreFailed)
	}
	return r, nil
}

func mixedInlineWorkspace(live hir.Package) bool {
	if len(live.StateLayouts)+len(live.StateTransactions) > 0 || hasClosureTargets(live) {
		return false
	}
	inline := false
	carriers := map[hir.Type]bool{hir.TypeClosureI32: true}
	for _, m := range live.Modules {
		for _, record := range m.Structs {
			for _, field := range record.Fields {
				if hir.IsClosureI32(field.Type) {
					return false
				}
			}
		}
		for _, fn := range m.Functions {
			if closureSourceFunction(fn, carriers) {
				return false
			}
			inline = inline || fn.InlineBody != ""
		}
	}
	return inline
}
