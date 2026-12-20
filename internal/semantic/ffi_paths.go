package semantic

import (
	"context"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/diagnostic"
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
	Consumers          []hir.SymbolID
	Module             string
	Package            hir.PackageID
	Kind, Name, Status string
	At                 hir.Span
	Steps              []FFIStep
	Truncated          bool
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
	release                                  *symbol
	provenLoop                               bool
	breaks                                   ffiState
	repeatedCleanup, borrowAfterRelease      bool
	header                                   ffiState
	proof                                    *ffiEvidence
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

func (f *ffiFlow) consume(s ffiState, kind string, at diagnostic.Span) ffiState {
	if f.proof != nil {
		if s&finishedFFI != 0 {
			f.remember("duplicate", kind, at, finishedFFI)
		}
		f.remember("verified", kind, at, s)
		f.proof.routes.finished = f.proof.routes.pick(s).push(kind, at)
	}
	if s&finishedFFI != 0 {
		f.duplicate = true
	}
	return finishedFFI
}

func (f *ffiFlow) adoptionField(e *ast.Expression) *ast.Expression {
	if f.raw == nil {
		return nil
	}
	return f.a.adoptionField(e, f.raw, f.release)
}

func (f *ffiFlow) block(b *ast.Block, s ffiState) ffiState {
	if b == nil {
		return s
	}
	for i := 0; i < len(b.Statements); i++ {
		if f.raw != nil && f.header == 0 {
			// Inside a loop retain the transferred state until the next edge
			// so a consume followed by a jump cannot look like a stable header.
			s &= pendingFFI
		}
		if s == 0 || f.a.canceled() {
			break
		}
		st := &b.Statements[i]
		if st.Binding != nil {
			if joined, n, ok := f.releaseBranches(st.Binding, b.Statements[i+1:], b.Tail, s); ok {
				s = joined
				i += n
				if i == len(b.Statements) {
					return s
				}
				continue
			}
			e := st.Binding.Expression
			if field := f.adoptionField(e); field != nil {
				f.a.adopted[field] = true
				s = f.consume(s, "adopt", e.Span)
			} else {
				s = f.expr(e, s)
			}
			continue
		}
		switch st.Kind {
		case syntax.KindFor:
			// forAsWhile relies on the scalar-only header contract.
			if st.For == nil || st.For.Body == nil {
				f.uncertain(st.Span, s)
				continue
			}
			if init := st.For.Initializer; init != nil {
				if init.Binding != nil {
					s = f.expr(init.Binding.Expression, s)
				} else if init.Kind == syntax.KindAssignment {
					s = f.assignment(init, s)
				} else {
					s = f.expr(init.Expression, s)
				}
			}
			s = f.expr(forAsWhile(st.For), s)
		case syntax.KindBreak, syntax.KindContinue:
			f.loopEdge(st, s)
			return 0
		case syntax.KindAssignment:
			s = f.assignment(st, s)
		case syntax.KindByteFor, syntax.KindDefer:
			f.uncertain(st.Span, s)
		case syntax.KindReturn:
			s = f.expr(st.Expression, s)
			if s&pendingFFI != 0 {
				f.missing = true
				f.remember("missing", "return", st.Span, s)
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
			f.uncertain(e.Span, s)
			return s
		}
		cond := c[0]
		if f.receiver != nil && cond.Kind == syntax.KindBinary && len(cond.Children) == 2 && (cond.Text == "==" || cond.Text == "!=") {
			left, right := cond.Children[0], cond.Children[1]
			if left.Kind == syntax.KindLiteral {
				left, right = right, left
			}
			if call := directFFICall(left); call != nil && len(call.Children) == 2 && f.target(call.Children[1]) && right.Kind == syntax.KindLiteral && right.Text == "0" {
				fn := f.a.resolved[call.Children[0]]
				if fn != nil && len(fn.ownership.Slots) == 2 && fn.ownership.Slots[0] == hir.ConsumeSuccess {
					return f.releaseEdges(fn, call, c, s, cond.Text == "==")
				}
			}
		}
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
		base := f.routes()
		f.branch(base, yes, "then", cond.Span)
		yes = f.expr(c[1], yes)
		taken := f.routes()
		f.branch(base, no, "else", cond.Span)
		if len(c) > 2 {
			no = f.expr(c[2], no)
		}
		if f.proof != nil {
			f.proof.routes.merge(taken, yes)
		}
		return yes | no
	case syntax.KindSwitch:
		if len(c) < 2 {
			f.uncertain(e.Span, s)
			return s
		}
		s = f.expr(c[0], s)
		var joined ffiState
		base := f.routes()
		var routes ffiRoutes
		for _, arm := range c[1:] {
			if arm == nil || len(arm.Children) != 2 {
				f.uncertain(e.Span, s)
				return s
			}
			f.branch(base, s, "case", arm.Span)
			state := f.expr(arm.Children[1], s)
			routes.merge(f.routes(), state)
			joined |= state
		}
		if f.proof != nil {
			f.proof.routes = routes
		}
		return joined
	case syntax.KindBinary:
		if len(c) == 2 && (e.Text == "&&" || e.Text == "||") {
			s = f.expr(c[0], s)
			base := f.routes()
			f.branch(base, s, "evaluate-right", c[0].Span)
			right := f.expr(c[1], s)
			taken := f.routes()
			f.branch(base, s, "short-circuit", c[0].Span)
			if f.proof != nil {
				f.proof.routes.merge(taken, right)
			}
			return s | right
		}
	case syntax.KindCall:
		if len(c) == 0 {
			f.uncertain(e.Span, s)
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
					if f.release != nil {
						if fn.underlyingFFI() != f.release {
							f.uncertain(e.Span, s)
						} else {
							if f.a.reviewedTransfers == nil {
								f.a.reviewedTransfers = make(map[*ast.Expression]bool)
							}
							f.a.reviewedTransfers[arg] = true
						}
					}
					consumes++
					if f.proof != nil && f.receiver != nil {
						f.proof.consumers = append(f.proof.consumers, fn.underlyingFFI().id)
					}
					if mode.OnSuccess() {
						f.conditional = true
						f.remember("conditional", "consume-on-success", e.Span, s)
					}
					continue
				}
				if mode == hir.Borrow && f.receiver != nil && s&finishedFFI != 0 {
					f.borrowAfterRelease = true
					f.remember("unknown", "borrow-after-release", arg.Span, s)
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
			s = f.consume(s, "consume", e.Span)
		}
		return s
	case syntax.KindWhile:
		return f.loop(e, s)
	case syntax.KindRegion:
		f.uncertain(e.Span, s)
	}
	if f.target(e) || e.Closure != nil || e.ClosureValue != nil {
		f.uncertain(e.Span, s)
	}
	for _, child := range c {
		s = f.expr(child, s)
	}
	if e.Kind == syntax.KindPropagate && s&pendingFFI != 0 {
		f.missing = true
		f.remember("missing", "propagate", e.Span, s)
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

type releaseFact uint8

const (
	releaseUnknown releaseFact = iota
	releaseCode
	releaseSucceeded
	releaseFailed
	zeroCode
)

// Facts are keyed by resolved declarations. A mutation, arbitrary call or
// unknown transfer ends propagation rather than guessing an ownership state.
func (f *ffiFlow) releaseFact(e *ast.Expression, facts map[*symbol]releaseFact) releaseFact {
	if e == nil {
		return releaseUnknown
	}
	switch e.Kind {
	case syntax.KindLiteral:
		if e.Text == "0" {
			return zeroCode
		}
	case syntax.KindPath:
		return facts[f.a.resolved[e]]
	case syntax.KindGroup, syntax.KindPrefix:
		if len(e.Children) == 1 {
			x := f.releaseFact(e.Children[0], facts)
			if e.Kind == syntax.KindGroup {
				return x
			}
			if e.Text == "!" {
				if x == releaseSucceeded {
					return releaseFailed
				}
				if x == releaseFailed {
					return releaseSucceeded
				}
			}
		}
	case syntax.KindBinary:
		if len(e.Children) == 2 && (e.Text == "==" || e.Text == "!=") {
			a, b := f.releaseFact(e.Children[0], facts), f.releaseFact(e.Children[1], facts)
			if a == zeroCode {
				a, b = b, a
			}
			if a == releaseCode && b == zeroCode {
				if e.Text == "==" {
					return releaseSucceeded
				}
				return releaseFailed
			}
		}
	}
	return releaseUnknown
}

// Project a joint status onto each participating field. Only side-effect
// free arguments qualify, so skipping argument traversal cannot hide an exit.
func (f *ffiFlow) conditionalConsumer(call *ast.Expression) *symbol {
	if call == nil || len(call.Children) < 2 {
		return nil
	}
	fn := f.a.resolved[call.Children[0]]
	if fn == nil || len(fn.ownership.Slots) != len(call.Children) {
		return nil
	}
	found := false
	for i, arg := range call.Children[1:] {
		if f.target(arg) {
			if found || fn.ownership.Slots[i] != hir.ConsumeSuccess {
				return nil
			}
			found = true
			continue
		}
		if arg.Kind == syntax.KindFieldExpr && len(arg.Children) == 1 && f.a.resolved[arg.Children[0]] == f.receiver {
			continue
		}
		if arg.Kind != syntax.KindPath && arg.Kind != syntax.KindLiteral {
			return nil
		}
	}
	if found {
		return fn
	}
	return nil
}

func (f *ffiFlow) releaseBranches(binding *ast.Binding, rest []ast.Statement, tail *ast.Expression, s ffiState) (ffiState, int, bool) {
	if f.receiver == nil || binding.Mutable {
		return 0, 0, false
	}
	call := directFFICall(binding.Expression)
	fn := f.conditionalConsumer(call)
	status := f.a.bindingSymbols[binding]
	if status == nil || fn == nil {
		return 0, 0, false
	}
	facts := map[*symbol]releaseFact{status: releaseCode}
	for i := 0; i <= len(rest); i++ {
		st := &ast.Statement{Kind: syntax.KindExprStmt, Expression: tail}
		if i < len(rest) {
			st = &rest[i]
		}
		if x := st.Binding; x != nil && !x.Mutable && x.Expression != nil {
			fact := f.releaseFact(x.Expression, facts)
			if fact == releaseUnknown && x.Expression.Kind != syntax.KindLiteral {
				break
			}
			if sym := f.a.bindingSymbols[x]; sym != nil {
				facts[sym] = fact
			}
			continue
		}
		e := st.Expression
		if st.Kind != syntax.KindExprStmt || e == nil || e.Kind != syntax.KindIf || len(e.Children) < 2 {
			break
		}
		fact := f.releaseFact(e.Children[0], facts)
		if fact != releaseSucceeded && fact != releaseFailed {
			break
		}
		return f.releaseEdges(fn, call, e.Children, s, fact == releaseSucceeded), i + 1, true
	}
	return 0, 0, false
}
func (f *ffiFlow) releaseEdges(fn *symbol, call *ast.Expression, c []*ast.Expression, s ffiState, successThen bool) ffiState {
	if f.release != nil && fn.underlyingFFI() != f.release {
		f.uncertain(call.Span, s)
	}
	cond := c[0]
	if f.proof != nil {
		f.proof.consumers = append(f.proof.consumers, fn.underlyingFFI().id)
	}
	base := f.routes()
	var routes ffiRoutes
	var joined ffiState
	for i, kind := range []string{"then", "else"} {
		f.branch(base, s, kind, cond.Span)
		edge := s
		if (i == 0) == successThen {
			edge = f.consume(s, "consume-on-success", call.Span)
		} else {
			f.branch(f.routes(), s, "release-failed-retained", call.Span)
		}
		if i+1 < len(c) {
			edge = f.expr(c[i+1], edge)
		}
		routes.merge(f.routes(), edge)
		joined |= edge
	}
	if f.proof != nil {
		f.proof.routes = routes
	}
	return joined
}
