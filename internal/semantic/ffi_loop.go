package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/syntax"
)

func (f *ffiFlow) uncertain(at diagnostic.Span, s ffiState) {
	f.unknown = true
	f.remember("unknown", "unknown", at, s)
}

// Only scalar locals can be updated while an obligation is pending. Walk
// the RHS even for counters: a call can propagate before cleanup.
func (f *ffiFlow) assignment(st *ast.Statement, s ffiState) ffiState {
	target := f.a.resolved[st.Target]
	if target == nil || st.Target.Kind != syntax.KindPath || target == f.status || target == f.raw || !forHeaderScalar(target.typ) {
		f.uncertain(st.Span, s)
		return s
	}
	return f.expr(st.Expression, s)
}

// The only accepted fixed point is the entry state. A changed back edge
// cannot widen the set of obligations. The zero-iteration exit stays live.
// The ordinary resource pass independently checks transferred raw bindings.
func (f *ffiFlow) loop(e *ast.Expression, s ffiState) ffiState {
	if len(e.Children) != 2 || e.Children[0] == nil || e.Children[1] == nil {
		f.uncertain(e.Span, s)
		return s
	}
	cond := e.Children[0]
	if f.expr(cond, s) != s {
		f.uncertain(cond.Span, s)
	}
	base, outer := f.routes(), f.header
	f.header = s
	f.branch(base, s, "then", cond.Span)
	back := f.expr(e.Children[1], s)
	if back != 0 && back != s {
		f.uncertain(e.Span, back)
	}
	f.header = outer
	if f.proof != nil {
		f.proof.routes = base
	}
	return s
}

func (f *ffiFlow) loopEdge(st *ast.Statement, s ffiState) {
	if f.header != 0 {
		if s != f.header {
			f.uncertain(st.Span, s)
		}
		return
	}
	// The acquisition is local to an enclosing iteration. The binding's
	// scope ends on both jumps, before the next statement in the suffix.
	if s&pendingFFI != 0 {
		kind := "break"
		if st.Kind == syntax.KindContinue {
			kind = "continue"
		}
		f.missing = true
		f.remember("missing", kind, st.Span, pendingFFI)
	}
}
