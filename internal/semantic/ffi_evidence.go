package semantic

import (
	"slices"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/hir"
)

// FFIStep belongs to one representative source path, not a runtime trace.
type FFIStep struct {
	Kind string
	At   hir.Span
}

const ffiStepLimit = 16

// Immutable prefixes let alternative branches share their history. Keep
// the final event even when intermediate branches exceed the budget.
type ffiNode struct {
	prev  *ffiNode
	kind  string
	at    diagnostic.Span
	depth int
}

func (n *ffiNode) push(kind string, at diagnostic.Span) *ffiNode {
	depth := 1
	if n != nil {
		depth = n.depth + 1
		if n.depth > ffiStepLimit {
			n = n.prev
			depth = ffiStepLimit + 1
		}
	}
	return &ffiNode{n, kind, at, depth}
}

type ffiRoutes struct{ pending, finished *ffiNode }

func (r ffiRoutes) pick(s ffiState) *ffiNode {
	if s&pendingFFI != 0 {
		return r.pending
	}
	return r.finished
}

func (r *ffiRoutes) merge(other ffiRoutes, state ffiState) {
	if state&pendingFFI != 0 {
		r.pending = other.pending
	}
	if state&finishedFFI != 0 {
		r.finished = other.finished
	}
}

type ffiEvidence struct {
	consumers []hir.SymbolID
	routes    ffiRoutes
	examples  map[string]*ffiNode
}

func (f *ffiFlow) remember(status, kind string, at diagnostic.Span, s ffiState) {
	if p := f.proof; p != nil && p.examples[status] == nil {
		p.examples[status] = p.routes.pick(s).push(kind, at)
	}
}

func (f *ffiFlow) routes() ffiRoutes {
	if f.proof == nil {
		return ffiRoutes{}
	}
	return f.proof.routes
}

func (f *ffiFlow) branch(base ffiRoutes, s ffiState, kind string, at diagnostic.Span) {
	if f.proof == nil {
		return
	}
	if s&pendingFFI != 0 {
		base.pending = base.pending.push(kind, at)
	}
	if s&finishedFFI != 0 {
		base.finished = base.finished.push(kind, at)
	}
	f.proof.routes = base
}

func (f *ffiFlow) analyze(m *moduleScope, kind, name string, at diagnostic.Span, b *ast.Block) string {
	if f.a.observeFFI {
		f.proof = &ffiEvidence{examples: make(map[string]*ffiNode)}
	}
	end := f.block(b, pendingFFI)
	status := f.result(end)
	if f.proof != nil {
		if end&pendingFFI != 0 && b.Span.EndByte > 0 {
			f.remember("missing", "fallthrough", diagnostic.Span{StartByte: b.Span.EndByte - 1, EndByte: b.Span.EndByte}, pendingFFI)
		}
		f.a.recordFFI(m, kind, name, status, span(m.file.Path, at), f.proof.examples[status], f.proof.consumers...)
	}
	return status
}

func (a *analyzer) recordFFI(m *moduleScope, kind, name, status string, at hir.Span, n *ffiNode, consumers ...hir.SymbolID) {
	if !a.observeFFI {
		return
	}
	path := FFIPath{Consumers: consumers, Module: m.file.Module.Path, Package: m.file.Package, Kind: kind, Name: name, Status: status, At: at}
	if n != nil && n.depth > ffiStepLimit {
		path.Truncated = true
	}
	for ; n != nil; n = n.prev {
		if path.Truncated && n.depth == ffiStepLimit {
			continue
		}
		path.Steps = append(path.Steps, FFIStep{n.kind, span(m.file.Path, n.at)})
	}
	slices.Reverse(path.Steps)
	a.ffiPaths = append(a.ffiPaths, path)
}
