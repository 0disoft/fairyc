package cbackend

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

// BuildUnit keeps small builds in one translation unit. Larger builds carry a
// private shared header and function-boundary sources, each including it once.
// Literal storage and callback adapters have a single definition across sources.
type BuildUnit struct {
	Unit    Unit
	Header  string
	Sources []string
}

const DefaultPartitionBytes = 2 << 20

func EmitBuild(program mir.Program, entry string, profile Profile, storageTransfers bool) (BuildUnit, error) {
	return emitBuild(context.Background(), program, entry, profile, storageTransfers, DefaultPartitionBytes, partitionPolicy{})
}

func EmitBuildContext(ctx context.Context, program mir.Program, entry string, profile Profile, storageTransfers bool, partitionBytes int) (BuildUnit, error) {
	return emitBuild(ctx, program, entry, profile, storageTransfers, partitionBytes, partitionPolicy{})
}

// EmitPrivateApplicationBuild generates a shared header for project C and
// keeps the verified Fairy functions it uses.
func EmitPrivateApplicationBuild(ctx context.Context, program mir.Program, entry string, profile Profile, storageTransfers bool, partitionBytes int, names []string) (BuildUnit, error) {
	return emitBuild(ctx, program, entry, profile, storageTransfers, partitionBytes, partitionPolicy{application: true, privateFunctions: names})
}

// EmitDevelopmentBuild isolates edits
// in large generated Linux builds. Application C owns a separate header contract.
func EmitDevelopmentBuild(ctx context.Context, program mir.Program, entry string, profile Profile, storageTransfers bool) (BuildUnit, error) {
	return emitBuild(ctx, program, entry, profile, storageTransfers, DefaultPartitionBytes, partitionPolicy{incremental: profile.Target == target.X8664LinuxGNU && profile.DebugSources == nil})
}

type partitionPolicy struct {
	application      bool
	privateFunctions []string
	incremental      bool
}

func emitBuild(ctx context.Context, program mir.Program, entry string, profile Profile, storageTransfers bool, budget int, policy partitionPolicy) (BuildUnit, error) {
	if budget <= 0 || budget > 2<<20 {
		return BuildUnit{}, fmt.Errorf("invalid C partition budget")
	}
	plan, err := prepareEmission(ctx, program, profile, emissionRequest{
		entry: entry, storageTransfers: storageTransfers, additionalRoots: policy.privateFunctions,
	})
	if err != nil {
		return BuildUnit{}, err
	}
	e := &emitter{analysis: plan, partitioned: true}
	bodies, err := e.emitUnitBodies()
	if err != nil {
		return BuildUnit{}, err
	}
	var sourceBodies []string
	var inlineBodies []string
	total := 0
	for _, body := range bodies.dropHelpers {
		sourceBodies = append(sourceBodies, body)
		total += len(body)
	}
	for index, body := range bodies.functions {
		if plan.functions[index].InlineBody != "" {
			inlineBodies = append(inlineBodies, body)
		} else {
			sourceBodies = append(sourceBodies, body)
		}
		total += len(body)
	}
	// Debug builds use the partition driver even for small programs so
	// generated sources get uniform DWARF flags and bypass native caches.
	if total <= budget && (!policy.incremental || total <= 64<<10) && !policy.application && profile.DebugSources == nil {
		e.partitioned = false
		unit, err := e.emitUnitFromBodies(bodies)
		return BuildUnit{Unit: unit}, err
	}
	var header strings.Builder
	header.WriteString("#ifndef FY_BOOTSTRAP_PROJECT_H\n#define FY_BOOTSTRAP_PROJECT_H\n")
	if err := e.emitPreamble(&header); err != nil {
		return BuildUnit{}, err
	}
	for index := range plan.foreignFunctions {
		e.emitForeignMacroGuard(&header, index)
	}
	for index := range plan.foreignFunctions {
		if err := e.emitForeignPrototype(&header, index); err != nil {
			return BuildUnit{}, err
		}
	}
	var prototypes []string
	if policy.incremental && len(inlineBodies) == 0 {
		prototypes = make([]string, len(plan.functions))
	}
	for index := range plan.functions {
		var prototype strings.Builder
		dst := &header
		if prototypes != nil {
			dst = &prototype
		}
		if err := e.emitPrototype(dst, index); err != nil {
			return BuildUnit{}, err
		}
		if prototypes != nil {
			prototypes[index] = prototype.String()
		}
	}
	for _, index := range e.callbackTargets() {
		prototype, err := e.callbackPrototype(index)
		if err != nil {
			return BuildUnit{}, err
		}
		header.WriteString(prototype + ";\n")
	}
	for _, index := range e.closureTargets() {
		header.WriteString(closureAdapterPrototype(index) + ";\n")
	}
	e.emitDropHelperPrototypes(&header)
	var literals []string
	for _, storage := range []map[string]string{plan.byteStringStorage, plan.stringStorage, plan.cStringStorage} {
		symbols := make([]string, 0, len(storage))
		for symbol := range storage {
			symbols = append(symbols, symbol)
		}
		slices.Sort(symbols)
		for _, symbol := range symbols {
			value := storage[symbol]
			length := max(1, len(value))
			fmt.Fprintf(&header, "extern const uint8_t %s[%d];\n", symbol, length)
			var definition strings.Builder
			emitStaticStorageLinkage(&definition, map[string]string{symbol: value}, true, "")
			literals = append(literals, definition.String())
		}
	}
	for _, body := range inlineBodies {
		header.WriteString(body)
	}
	if len(policy.privateFunctions) != 0 {
		e.emitPrivateApplicationBindings(&header, entry, policy.privateFunctions)
	}
	header.WriteString("#endif\n")
	const include = "#include \"fy_bootstrap.h\"\n"
	stableBodies := profile.Target == target.X8664LinuxGNU && budget == DefaultPartitionBytes
	var sources []string
	compact := policy.incremental && total <= 512<<10 && plan.entryIndex >= 0
	if compact {
		sources = compactDevelopmentGroups(plan.functions, bodies, include, plan.entryIndex)
	} else if policy.incremental {
		sources = developmentGroups(plan.functions, bodies, include)
	}
	if len(sources) == 0 {
		sources = appendPartitionGroups(nil, sourceBodies, include, budget, stableBodies)
	}
	if !compact {
		sources = appendPartitionGroups(sources, literals, include, budget, false)
	}
	var entrySource strings.Builder
	e.emitClosureAdapters(&entrySource)
	if err := e.emitCallbackAdapters(&entrySource); err != nil {
		return BuildUnit{}, err
	}
	if err := e.emitEntry(&entrySource); err != nil {
		return BuildUnit{}, err
	}
	if compact {
		sources = appendPartitionGroups(sources, append(literals, entrySource.String()), include, budget, false)
	} else {
		sources = append(sources, include+entrySource.String())
	}
	if prototypes != nil {
		var names []string
		if len(plan.structTypes) == 0 && len(plan.foreignFunctions) == 0 {
			names = stableFunctionNames(plan.functions)
		}
		for i, source := range sources {
			source = localPrototypes(source, include, prototypes)
			if names != nil {
				source = stableTokens(source, names)
			}
			sources[i] = source
		}
	}
	unit, err := e.unitMetadata("")
	if err := ctx.Err(); err != nil {
		return BuildUnit{}, err
	}
	return BuildUnit{Unit: unit, Header: header.String(), Sources: sources}, err
}

// Packing backwards gives the earliest start of each suffix that still fits
// in the minimum number of files. A single oversized body stays indivisible.
func partitionSuffixStarts(fragments []string, capacity int) []int {
	var starts []int
	for end := len(fragments); end > 0; {
		start := end - 1
		size := len(fragments[start])
		for start > 0 && size+len(fragments[start-1]) <= capacity {
			start--
			size += len(fragments[start])
		}
		starts = append(starts, start)
		end = start
	}
	return starts
}

func appendPartitionGroups(sources, fragments []string, include string, budget int, stable bool) []string {
	capacity := budget - len(include)
	var starts []int
	if stable {
		starts = partitionSuffixStarts(fragments, capacity)
	}
	for start := 0; start < len(fragments); {
		limit := len(fragments)
		if len(starts) > 1 {
			// Prefer a function-count boundary so a body growing by a few
			// bytes need not move every subsequent partition. Leave enough
			// space for the suffix even when function sizes are uneven.
			remaining := len(fragments) - start
			preferred := start + (remaining+len(starts)-1)/len(starts)
			starts = starts[:len(starts)-1]
			limit = max(preferred, starts[len(starts)-1])
		}
		end := start + 1
		size := len(fragments[start])
		for end < limit && size+len(fragments[end]) <= capacity {
			size += len(fragments[end])
			end++
		}
		var group strings.Builder
		group.Grow(len(include) + size)
		group.WriteString(include)
		for _, fragment := range fragments[start:end] {
			group.WriteString(fragment)
		}
		sources = append(sources, group.String())
		start = end
	}
	return sources
}
