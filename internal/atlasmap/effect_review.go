package atlasmap

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semanticsnapshot"
)

const (
	maxEffectReviewPackages = 256
	maxEffectReviewCalls    = 65536
	maxEffectReviewSymbols  = 4096
)

type EffectReview struct {
	Schema           string                 `json:"schema"`
	Scope            string                 `json:"scope"`
	State            string                 `json:"state"`
	PackageUID       string                 `json:"packageUid"`
	PackageInstance  string                 `json:"packageInstance"`
	Entry            *EffectReviewSymbol    `json:"entry,omitempty"`
	DeclaredEffects  []string               `json:"declaredEffects"`
	ReachableEffects []string               `json:"reachableEffects"`
	EffectSources    []EffectReviewSource   `json:"effectSources"`
	Calls            []EffectReviewCall     `json:"calls"`
	ExternalCalls    []EffectReviewExternal `json:"externalCalls"`
	Omissions        []string               `json:"omissions"`
}

type EffectReviewSymbol struct {
	PackageInstance string `json:"packageInstance"`
	Module          string `json:"module"`
	Name            string `json:"name"`
	Symbol          string `json:"symbol"`
	Specialization  string `json:"specialization,omitempty"`
}

type EffectReviewSource struct {
	Declaration EffectReviewSymbol `json:"declaration"`
	Effects     []string           `json:"effects"`
	InSubject   bool               `json:"inSubject"`
	Reached     bool               `json:"reached"`
}

type EffectReviewCall struct {
	Kind      string             `json:"kind"`
	Caller    EffectReviewSymbol `json:"caller"`
	Callee    EffectReviewSymbol `json:"callee"`
	Source    string             `json:"source"`
	StartByte int                `json:"startByte"`
	EndByte   int                `json:"endByte"`
}

type EffectReviewExternal struct {
	Caller    EffectReviewSymbol `json:"caller"`
	ABI       string             `json:"abi"`
	LinkName  string             `json:"linkName"`
	Source    string             `json:"source"`
	StartByte int                `json:"startByte"`
	EndByte   int                `json:"endByte"`
}

// ReviewEffects follows exact direct calls in the current Atlas workspace.
// Its effect sets describe declarations and its omissions preserve opaque boundaries.
func ReviewEffects(partitions []Partition, expectations map[string]LoadExpectation, uid, selector string) (EffectReview, error) {
	return ReviewCheckedEffects(partitions, expectations, uid, selector, compiler.Result{}, nil)
}

// ReviewCheckedEffects can join cleanup edges using the same verified MIR
// and package identities that produced these partitions.
func ReviewCheckedEffects(partitions []Partition, expectations map[string]LoadExpectation, uid, selector string, result compiler.Result, ids map[string]hir.PackageID) (EffectReview, error) {
	var instance string
	for _, partition := range partitions {
		header := partition.data.header
		if header.PackageUID == uid {
			if instance != "" {
				return EffectReview{}, fmt.Errorf("effect review package UID has multiple feature instances")
			}
			instance = header.PackageInstance
		}
	}
	if instance == "" {
		return EffectReview{}, fmt.Errorf("effect review package UID was not found")
	}
	packages := make(map[string]*QueryIndex)
	index, err := joinWorkspaceCalls(partitions, expectations, WorkspaceCallBudget{
		MaxPackages: maxEffectReviewPackages, MaxCalls: maxEffectReviewCalls,
	}, LogicalSchemaV3, packages)
	if err != nil {
		return EffectReview{}, err
	}
	return index.reviewEffects(packages, instance, selector, effectCleanups(result, packages, ids))
}

func (index *WorkspaceCallIndex) reviewEffects(packages map[string]*QueryIndex, instance, selector string, cleanup effectCleanupGraph) (EffectReview, error) {
	pkg := packages[instance]
	report := EffectReview{Schema: "fairyc.atlas-effect-review/v1", Scope: "resolved-call-effects",
		State: "bounded", PackageUID: pkg.header.PackageUID, PackageInstance: instance,
		Calls: []EffectReviewCall{}, EffectSources: []EffectReviewSource{}, ExternalCalls: []EffectReviewExternal{}}
	queue := []workspaceCallEndpoint{}
	visited := make(map[workspaceCallEndpoint]bool)
	omissions := make(map[string]bool)
	enqueue := func(endpoint workspaceCallEndpoint) {
		if visited[endpoint] || visited[workspaceCallEndpoint{symbol: endpoint.symbol}] {
			return
		}
		if len(queue) == maxEffectReviewSymbols {
			omissions["symbol-limit"] = true
			return
		}
		visited[endpoint] = true
		queue = append(queue, endpoint)
	}
	declared, reachable := make(map[string]bool), make(map[string]bool)
	sources := make(map[WorkspaceSymbol]EffectReviewSource)
	collect := func(symbol WorkspaceSymbol, node indexedQueryNode, inSubject bool) {
		effects := node.declaration.Effects
		if node.declaration.Key.Kind == semanticsnapshot.DeclarationResource {
			effects = node.declaration.DropEffects
		}
		if len(effects) == 0 {
			return
		}
		source := sources[symbol]
		source.Declaration = effectReviewSymbol(node, "")
		source.Effects = effects
		set := reachable
		if inSubject {
			source.InSubject = true
			set = declared
		} else {
			source.Reached = true
		}
		for _, effect := range effects {
			set[effect] = true
		}
		sources[symbol] = source
	}
	if selector == "" {
		for _, node := range pkg.nodes {
			symbol := WorkspaceSymbol{instance, node.symbol.Visible}
			switch node.declaration.Key.Kind {
			case semanticsnapshot.DeclarationForeignFunction:
				collect(symbol, node, true)
			case semanticsnapshot.DeclarationFunction, semanticsnapshot.DeclarationResource:
				collect(symbol, node, true)
				enqueue(workspaceCallEndpoint{symbol: symbol})
			}
		}
	} else {
		symbol, specialization, err := index.ResolveCallSelector(instance, selector)
		if err != nil {
			return EffectReview{}, err
		}
		node := pkg.nodes[pkg.byVisible[symbol.Symbol]]
		if node.declaration.Key.Kind != semanticsnapshot.DeclarationFunction {
			return EffectReview{}, fmt.Errorf("effect review entry must be a Fairy C function")
		}
		entry := effectReviewSymbol(node, specialization)
		report.Entry = &entry
		collect(symbol, node, true)
		enqueue(workspaceCallEndpoint{symbol, specialization})
	}
	// Atlas partitions carry the workspace snapshot's call completeness. Unknown
	// sites from that record cannot be assigned to a particular caller or package.
	for _, completeness := range pkg.completeness {
		if completeness.Relation == "calls" {
			for _, reason := range completeness.Reasons {
				if reason == ordinaryCleanupOmission && cleanup.complete && cleanup.recovered == completeness.Unknown {
					continue
				}
				if reason != "external-ffi" { // Exact foreign call sites are reported separately.
					omissions[reason] = true
				}
			}
		}
	}
	follow := func(source, target workspaceCallEndpoint, kind, path string, start, end int) {
		if len(report.Calls) >= maxEffectReviewCalls {
			omissions["call-limit"] = true
			return
		}
		from, to := packages[source.symbol.PackageInstance], packages[target.symbol.PackageInstance]
		caller := from.nodes[from.byVisible[source.symbol.Symbol]]
		callee := to.nodes[to.byVisible[target.symbol.Symbol]]
		report.Calls = append(report.Calls, EffectReviewCall{kind, effectReviewSymbol(caller, source.specialization), effectReviewSymbol(callee, target.specialization), path, start, end})
		collect(target.symbol, callee, false)
		enqueue(target)
	}
	for front := 0; front < len(queue); front++ {
		current := queue[front]
		owner := packages[current.symbol.PackageInstance]
		node := owner.nodes[owner.byVisible[current.symbol.Symbol]]
		if current.specialization == "" && len(node.declaration.TypeParameters) != 0 {
			omissions["generic-template-bodies"] = true
		}
		for _, position := range index.outgoing[current.symbol] {
			call := index.calls[position]
			if current.specialization != "" && call.SourceSpecialization != current.specialization {
				continue
			}
			follow(workspaceCallEndpoint{call.Source, call.SourceSpecialization}, workspaceCallEndpoint{call.Target, call.TargetSpecialization}, "direct", call.Span.Source, call.Span.StartByte, call.Span.EndByte)
		}
		for _, edge := range cleanup.outgoing[current.symbol] {
			if current.specialization != "" && edge.source.specialization != current.specialization {
				continue
			}
			_, path := edge.span.SourceFile()
			follow(edge.source, edge.target, edge.kind, path, edge.span.StartByte, edge.span.EndByte)
		}
		for _, position := range owner.outgoing[current.symbol.Symbol] {
			relation := owner.relations[position]
			if current.specialization != "" && relation.SourceSpecialization != current.specialization {
				continue
			}
			switch relation.Kind {
			case RelationDrops:
				if !cleanup.complete || !cleanup.bound[current] {
					omissions["drop-targets-not-joined"] = true
				}
			case RelationCallsForeign:
				if len(report.ExternalCalls) == maxEffectReviewCalls {
					return EffectReview{}, fmt.Errorf("effect review foreign calls exceed %d", maxEffectReviewCalls)
				}
				report.ExternalCalls = append(report.ExternalCalls, EffectReviewExternal{
					Caller: effectReviewSymbol(node, relation.SourceSpecialization),
					ABI:    relation.ABI, LinkName: relation.LinkName, Source: relation.Span.Source,
					StartByte: relation.Span.StartByte, EndByte: relation.Span.EndByte,
				})
				target := relation.Target
				if foreign := packages[target.PackageInstance]; foreign != nil {
					key := semanticsnapshot.DeclarationKey{PackageInstance: target.PackageInstance, Module: target.Module, Kind: target.Kind, Name: target.Name}
					if position, found := foreign.byKey[key]; found {
						callee := foreign.nodes[position]
						collect(WorkspaceSymbol{target.PackageInstance, callee.symbol.Visible}, callee, false)
					}
				}
			}
		}
	}
	report.DeclaredEffects = slices.Sorted(maps.Keys(declared))
	report.ReachableEffects = slices.Sorted(maps.Keys(reachable))
	report.Omissions = slices.Sorted(maps.Keys(omissions))
	for _, values := range []*[]string{&report.DeclaredEffects, &report.ReachableEffects, &report.Omissions} {
		if *values == nil {
			*values = []string{}
		}
	}
	report.EffectSources = append(report.EffectSources, slices.SortedFunc(maps.Values(sources), func(a, b EffectReviewSource) int {
		return compareEffectReviewSymbol(a.Declaration, b.Declaration)
	})...)
	slices.SortFunc(report.Calls, func(a, b EffectReviewCall) int {
		return cmp.Or(compareEffectReviewSymbol(a.Caller, b.Caller), cmp.Compare(a.Source, b.Source), cmp.Compare(a.StartByte, b.StartByte), cmp.Compare(a.EndByte, b.EndByte), cmp.Compare(a.Kind, b.Kind), compareEffectReviewSymbol(a.Callee, b.Callee))
	})
	report.Calls = slices.Compact(report.Calls)
	slices.SortFunc(report.ExternalCalls, func(a, b EffectReviewExternal) int {
		return cmp.Or(compareEffectReviewSymbol(a.Caller, b.Caller), cmp.Compare(a.Source, b.Source),
			cmp.Compare(a.StartByte, b.StartByte), cmp.Compare(a.EndByte, b.EndByte),
			cmp.Compare(a.ABI, b.ABI), cmp.Compare(a.LinkName, b.LinkName))
	})
	report.ExternalCalls = slices.Compact(report.ExternalCalls)
	if len(report.ExternalCalls) != 0 || len(report.Omissions) != 0 {
		report.State = "partial"
	}
	return report, nil
}

func effectReviewSymbol(node indexedQueryNode, specialization string) EffectReviewSymbol {
	key := node.declaration.Key
	return EffectReviewSymbol{key.PackageInstance, key.Module, key.Name, node.symbol.Visible, specialization}
}

func compareEffectReviewSymbol(a, b EffectReviewSymbol) int {
	return cmp.Or(cmp.Compare(a.PackageInstance, b.PackageInstance), cmp.Compare(a.Symbol, b.Symbol), cmp.Compare(a.Specialization, b.Specialization))
}

type effectCleanupEdge struct {
	source, target workspaceCallEndpoint
	span           hir.Span
	kind           string
}

type effectCleanupGraph struct {
	outgoing  map[WorkspaceSymbol][]effectCleanupEdge
	bound     map[workspaceCallEndpoint]bool
	complete  bool
	recovered int
}

func effectCleanups(result compiler.Result, packages map[string]*QueryIndex, ids map[string]hir.PackageID) effectCleanupGraph {
	if !result.Verified {
		return effectCleanupGraph{}
	}
	edges := effectCleanupGraph{outgoing: make(map[WorkspaceSymbol][]effectCleanupEdge), bound: make(map[workspaceCallEndpoint]bool)}
	graph := workspaceCleanupGraph(result, packages, ids, func(from, to workspaceCallEndpoint, span hir.Span, kind string) {
		edges.outgoing[from.symbol] = append(edges.outgoing[from.symbol], effectCleanupEdge{from, to, span, kind})
		if kind == "drop" {
			edges.bound[from] = true
		}
	})
	edges.complete, edges.recovered = graph.complete, graph.recovered
	return edges
}
