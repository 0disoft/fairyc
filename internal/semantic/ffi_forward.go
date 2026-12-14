package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// Summaries are exact substitutions, not a guess based on names. Only
// private, single-call functions forwarding all slots unchanged qualify.
func directFFICall(e *ast.Expression) *ast.Expression {
	for e != nil {
		switch e.Kind {
		case syntax.KindGroup, syntax.KindUnsafe:
			if len(e.Children) != 1 {
				return nil
			}
			e = e.Children[0]
		case syntax.KindBlock:
			if e.Block == nil {
				return nil
			}
			if len(e.Block.Statements) == 0 {
				e = e.Block.Tail
				continue
			}
			if len(e.Block.Statements) != 1 || e.Block.Tail != nil || e.Block.Statements[0].Kind != syntax.KindExprStmt {
				return nil
			}
			e = e.Block.Statements[0].Expression
		case syntax.KindCall:
			if len(e.Children) > 0 && e.Children[0].Kind == syntax.KindPath && e.Parallel == nil {
				return e
			}
			return nil
		default:
			return nil
		}
	}
	return nil
}

func (a *analyzer) inferFFIForwarders() {
	type edge struct {
		caller *symbol
		call   *ast.Expression
	}
	reverse := map[*symbol][]edge{}
	var queue []*symbol
	for fn, caller := range a.functions {
		if caller == nil || fn.Public || fn.Owner != "" || fn.LiftedClosure != nil || fn.SourceGeneric || fn.Body == nil || a.dropOwners[fn] != nil {
			continue
		}
		body := fn.Body
		e := body.Tail
		if len(body.Statements) != 0 {
			if len(body.Statements) != 1 || e != nil {
				continue
			}
			st := body.Statements[0]
			if st.Kind != syntax.KindReturn && !(st.Kind == syntax.KindExprStmt && caller.typ == hir.TypeVoid) {
				continue
			}
			e = st.Expression
		}
		call := directFFICall(e)
		if call == nil || len(call.Children) != len(fn.Parameters)+1 {
			continue
		}
		target := a.resolved[call.Children[0]]
		if target == nil || target.typ != caller.typ || target.foreign == nil && target.function == nil {
			continue
		}
		exact := true
		for i, arg := range call.Children[1:] {
			if arg.Kind != syntax.KindPath || a.resolved[arg] != a.parameter[&fn.Parameters[i]] {
				exact = false
				break
			}
		}
		if !exact {
			continue
		}
		if target.foreign != nil && len(target.ownership.Slots) > 0 && len(reverse[target]) == 0 {
			queue = append(queue, target)
		}
		reverse[target] = append(reverse[target], edge{caller, call})
	}
	for len(queue) > 0 {
		target := queue[0]
		queue = queue[1:]
		for _, e := range reverse[target] {
			if len(target.ownership.Slots) != len(e.caller.function.Parameters)+1 {
				continue
			}
			e.caller.ownership = target.ownership
			e.caller.ffiTarget = target.underlyingFFI()
			e.caller.forwardedCall = e.call
			queue = append(queue, e.caller)
		}
	}
}

func (s *symbol) underlyingFFI() *symbol {
	if s.ffiTarget != nil {
		return s.ffiTarget
	}
	return s
}
