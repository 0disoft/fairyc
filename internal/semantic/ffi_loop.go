package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/hir"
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
	// A failed conditional release leaves the original obligation at the
	// next header. Success exits consumed. A break can also exit retained.
	if f.receiver != nil && cond.Kind == syntax.KindBinary && cond.Text == "!=" && len(cond.Children) == 2 {
		left, right := cond.Children[0], cond.Children[1]
		if left.Kind == syntax.KindLiteral {
			left, right = right, left
		}
		if call := directFFICall(left); call != nil && len(call.Children) == 2 && f.target(call.Children[1]) && right.Kind == syntax.KindLiteral && right.Text == "0" {
			fn := f.a.resolved[call.Children[0]]
			if fn != nil && len(fn.ownership.Slots) == 2 && fn.ownership.Slots[0] == hir.ConsumeSuccess {
				outer, breaks, proven := f.header, f.breaks, f.provenLoop
				f.header, f.breaks, f.provenLoop = s, 0, true
				base := f.routes()
				f.branch(base, s, "release-failed-retained", call.Span)
				back := f.expr(e.Children[1], s)
				if back != 0 && back != s {
					f.backEdge(e.Span, back)
				}
				if f.proof != nil {
					f.proof.routes = base
					f.proof.consumers = append(f.proof.consumers, fn.underlyingFFI().id)
				}
				exit := f.consume(s, "consume-on-success", call.Span) | f.breaks
				f.header, f.breaks, f.provenLoop = outer, breaks, proven
				return exit
			}
		}
	}
	truth, known := f.guard(cond)
	if cond.Kind == syntax.KindLiteral && (cond.Text == "false" || cond.Text == "true") {
		truth, known = cond.Text == "true", true
	}
	if known && !truth {
		return s
	}
	body := s
	if !known {
		body = f.expr(cond, s)
	}
	if body != s {
		f.uncertain(cond.Span, s)
	}
	base, outer, outerBreaks := f.routes(), f.header, f.breaks
	outerProof := f.provenLoop
	f.provenLoop = known
	f.header, f.breaks = s, 0
	f.branch(base, body, "then", cond.Span)
	back := f.expr(e.Children[1], body)
	if back != 0 && back != s {
		f.backEdge(e.Span, back)
	}
	// An inner break can still reach an outer back edge.
	exit := s
	if f.receiver != nil {
		exit |= f.breaks | body
	}
	// With a proven true guard and stable back edges, only breaks
	// reach the suffix. Do not erase a pending non-terminating obligation.
	if known && f.breaks != 0 {
		exit = f.breaks
	}
	f.provenLoop = outerProof
	f.header, f.breaks = outer, outerBreaks
	if f.proof != nil {
		f.proof.routes = base
	}
	return exit
}

// A single source call can run repeatedly. Only fallthrough and
// continue re-enter the loop, never a break or return.
func (f *ffiFlow) backEdge(at diagnostic.Span, s ffiState) {
	if f.receiver != nil && f.header == pendingFFI && s&finishedFFI != 0 {
		f.repeatedCleanup = true
	}
	f.uncertain(at, s)
}

func (f *ffiFlow) loopEdge(st *ast.Statement, s ffiState) {
	if f.header != 0 {
		if st.Kind == syntax.KindBreak {
			f.breaks |= s
		}
		if s != f.header && st.Kind == syntax.KindContinue {
			f.backEdge(st.Span, s)
		} else if s != f.header && !f.provenLoop {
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
