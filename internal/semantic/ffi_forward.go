package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// Summaries are exact substitutions, not a guess based on names. Only
// private, single-call functions forwarding every parameter exactly once qualify.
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
		order  []int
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
		if len(body.Statements) > 0 && body.Statements[0].Binding != nil {
			// Also admit a single immutable result returned without transformation.
			b := body.Statements[0].Binding
			if b.Mutable {
				continue
			}
			if len(body.Statements) == 2 && body.Statements[1].Kind == syntax.KindReturn && e == nil {
				e = body.Statements[1].Expression
			} else if len(body.Statements) != 1 {
				continue
			}
			if e == nil || e.Kind != syntax.KindPath || a.bindingSymbols[b] == nil || a.resolved[e] != a.bindingSymbols[b] {
				continue
			}
			e = b.Expression
		} else if len(body.Statements) != 0 {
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
		slots := make(map[*symbol]int, len(fn.Parameters))
		for i := range fn.Parameters {
			if sym := a.parameter[&fn.Parameters[i]]; sym != nil {
				slots[sym] = i
			}
		}
		order := make([]int, 0, len(fn.Parameters))
		for _, arg := range call.Children[1:] {
			sym := a.resolved[arg]
			index, ok := slots[sym]
			if arg.Kind != syntax.KindPath || !ok {
				break
			}
			order = append(order, index)
			delete(slots, sym)
		}
		if len(order) != len(fn.Parameters) {
			continue
		}
		if target.foreign != nil && len(target.ownership.Slots) > 0 && len(reverse[target]) == 0 {
			queue = append(queue, target)
		}
		reverse[target] = append(reverse[target], edge{order, caller, call})
	}
	for len(queue) > 0 {
		target := queue[0]
		queue = queue[1:]
		for _, e := range reverse[target] {
			if len(target.ownership.Slots) != len(e.caller.function.Parameters)+1 {
				continue
			}
			modes := make([]hir.OwnershipMode, len(target.ownership.Slots))
			for i, j := range e.order {
				modes[j] = target.ownership.Slots[i]
			}
			modes[len(e.order)] = target.ownership.Slots[len(e.order)]
			e.caller.ownership = hir.OwnershipContract{Slots: modes}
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
