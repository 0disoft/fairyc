package semanticsnapshot

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

type omittedCallCoverage struct {
	cleanups int
	closures int
}

// OmittedCallSite retains a caller-relative observation in verified MIR.
// Repeated lowering of a deferred call counts once per source site and caller.
type OmittedCallSite struct {
	Span    hir.Span
	Callee  hir.SymbolID
	Kind    mir.TerminatorKind
	Foreign bool
}

// VisitOmittedCalls exposes the same sites counted in snapshot completeness
// to in-memory consumers with exact compiler bindings. Returning false stops
// traversal. Compiler-local IDs never enter serialized Atlas records.
func VisitOmittedCalls(fn mir.Function, summarized bool, visit func(OmittedCallSite) bool) bool {
	cleanup := fn.DropGlueFor != (hir.Type{}) && !summarized
	var seen map[OmittedCallSite]struct{}
	for _, block := range fn.Blocks {
		term := block.Terminator
		if term.Kind != mir.TerminatorClosureCall && !(cleanup && term.Kind == mir.TerminatorCall) {
			continue
		}
		site := OmittedCallSite{term.Span, term.Callee, term.Kind, term.ForeignABI != ""}
		if _, ok := seen[site]; ok {
			continue
		}
		if seen == nil {
			seen = make(map[OmittedCallSite]struct{})
		}
		seen[site] = struct{}{}
		if !visit(site) {
			return false
		}
	}
	return true
}

func countOmittedCalls(program mir.Program, summarizedCleanups map[hir.SymbolID]DeclarationKey) omittedCallCoverage {
	var coverage omittedCallCoverage
	for _, fn := range program.Functions {
		_, summarized := summarizedCleanups[fn.Symbol]
		VisitOmittedCalls(fn, summarized, func(site OmittedCallSite) bool {
			if site.Kind == mir.TerminatorClosureCall {
				coverage.closures++
			} else {
				coverage.cleanups++
			}
			return true
		})
	}
	return coverage
}
