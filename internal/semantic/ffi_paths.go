package semantic

import (
	"context"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

type ffiPathKey struct{}

// WithFFIPaths enables source evidence only for an explicit review.
func WithFFIPaths(ctx context.Context) context.Context {
	return context.WithValue(ctx, ffiPathKey{}, true)
}

// FFIPath describes a source-side obligation, never the implementation of C.
type FFIPath struct {
	Module             string
	Package            hir.PackageID
	Kind, Name, Status string
	At                 hir.Span
}

func (a *analyzer) recordFFI(m *moduleScope, kind, name, status string, at hir.Span) {
	if a.observeFFI {
		a.ffiPaths = append(a.ffiPaths, FFIPath{m.file.Module.Path, m.file.Package, kind, name, status, at})
	}
}

// A union represents alternatives at a join. Zero means no continuing edge.
// Analyze the non-null case only. For success-only acquisition, follow the
// zero-status case only when the result is a known immutable binding.
type ffiState uint8

const (
	pendingFFI ffiState = 1 << iota
	finishedFFI
)

type ffiFlow struct {
	a                                        *analyzer
	raw, status, receiver                    *symbol
	field                                    string
	missing, duplicate, unknown, conditional bool
}

func (f *ffiFlow) result(end ffiState) string {
	switch {
	case f.duplicate:
		return "duplicate"
	case f.unknown:
		return "unknown"
	case f.missing || end&pendingFFI != 0:
		return "missing"
	case f.conditional:
		return "conditional"
	default:
		return "verified"
	}
}

func (f *ffiFlow) target(e *ast.Expression) bool {
	if e == nil {
		return false
	}
	if f.raw != nil {
		return e.Kind == syntax.KindPath && f.a.resolved[e] == f.raw
	}
	return f.receiver != nil && e.Kind == syntax.KindFieldExpr && e.Text == f.field && len(e.Children) == 1 && f.a.resolved[e.Children[0]] == f.receiver
}

func (f *ffiFlow) consume(s ffiState) ffiState {
	if s&finishedFFI != 0 {
		f.duplicate = true
	}
	return finishedFFI
}

func (f *ffiFlow) block(b *ast.Block, s ffiState) ffiState {
	if b == nil {
		return s
	}
	for i := range b.Statements {
		if f.raw != nil {
			// A transferred raw binding now belongs to ordinary move checking.
			s &= pendingFFI
		}
		if s == 0 || f.a.canceled() {
			break
		}
		st := &b.Statements[i]
		if st.Binding != nil {
			e := st.Binding.Expression
			if f.raw != nil && f.a.adoptsRaw(e, f.raw) {
				f.a.adopted[e] = true
				s = f.consume(s)
			} else {
				s = f.expr(e, s)
			}
			continue
		}
		switch st.Kind {
		case syntax.KindWhile, syntax.KindFor, syntax.KindByteFor, syntax.KindBreak, syntax.KindContinue, syntax.KindDefer, syntax.KindAssignment:
			f.unknown = true
		case syntax.KindReturn:
			s = f.expr(st.Expression, s)
			if s&pendingFFI != 0 {
				f.missing = true
			}
			return 0
		default:
			s = f.expr(st.Expression, s)
		}
	}
	return f.expr(b.Tail, s)
}

func (f *ffiFlow) expr(e *ast.Expression, s ffiState) ffiState {
	if e == nil || s == 0 || f.raw != nil && s == finishedFFI {
		return s
	}
	c := e.Children
	switch e.Kind {
	case syntax.KindBlock:
		return f.block(e.Block, s)
	case syntax.KindIf:
		if len(c) < 2 {
			f.unknown = true
			return s
		}
		cond := c[0]
		yes, no := s, s
		if truth, known := f.guard(cond); known {
			if !truth {
				yes = 0
			} else {
				no = 0
			}
		} else {
			yes = f.expr(cond, s)
			no = yes
		}
		yes = f.expr(c[1], yes)
		if len(c) > 2 {
			no = f.expr(c[2], no)
		}
		return yes | no
	case syntax.KindSwitch:
		if len(c) < 2 {
			f.unknown = true
			return s
		}
		s = f.expr(c[0], s)
		var joined ffiState
		for _, arm := range c[1:] {
			if arm == nil || len(arm.Children) != 2 {
				f.unknown = true
				return s
			}
			joined |= f.expr(arm.Children[1], s)
		}
		return joined
	case syntax.KindBinary:
		if len(c) == 2 && (e.Text == "&&" || e.Text == "||") {
			s = f.expr(c[0], s)
			return s | f.expr(c[1], s)
		}
	case syntax.KindCall:
		if len(c) == 0 {
			f.unknown = true
			return s
		}
		// A method receiver is evaluated before the arguments and may
		// propagate an error before a later transfer is reached.
		if f.a.methodCalls[e] != nil && len(c[0].Children) == 1 {
			s = f.expr(c[0].Children[0], s)
		}
		fn := f.a.resolved[c[0]]
		consumes := 0
		for i, arg := range c[1:] {
			if f.target(arg) && fn != nil && i < len(fn.ownership.Slots) {
				mode := fn.ownership.Slots[i]
				if mode.Consumes() {
					consumes++
					f.conditional = f.conditional || mode.OnSuccess()
					continue
				}
				if mode == hir.Borrow && s == pendingFFI {
					continue
				}
			}
			s = f.expr(arg, s)
		}
		// Evaluate every argument before transferring ownership at the call.
		// A later argument may propagate an error before C runs.
		for ; consumes > 0 && s != 0; consumes-- {
			s = f.consume(s)
		}
		return s
	case syntax.KindWhile, syntax.KindRegion:
		f.unknown = true
	}
	if f.target(e) || e.Closure != nil || e.ClosureValue != nil {
		f.unknown = true
	}
	for _, child := range c {
		s = f.expr(child, s)
	}
	if e.Kind == syntax.KindPropagate && s&pendingFFI != 0 {
		f.missing = true
	}
	return s
}

func (f *ffiFlow) guard(cond *ast.Expression) (bool, bool) {
	if cond.Kind != syntax.KindBinary || len(cond.Children) != 2 || (cond.Text != "==" && cond.Text != "!=") {
		return false, false
	}
	left, right := cond.Children[0], cond.Children[1]
	if left.Kind == syntax.KindLiteral {
		left, right = right, left
	}
	if right.Kind != syntax.KindLiteral {
		return false, false
	}
	if right.Text == "null" && f.target(left) {
		return cond.Text == "!=", true
	}
	if right.Text == "0" && f.status != nil && f.a.resolved[left] == f.status {
		return cond.Text == "==", true
	}
	return false, false
}
