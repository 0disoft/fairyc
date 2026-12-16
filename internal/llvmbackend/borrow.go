package llvmbackend

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"maps"
	"slices"
)

// Classify scalar borrow uses with proven callee summaries. A copy inherits every use
// of its destination. Any escaping use, mixed direction or opaque operation
// loses the attribute. The result also participates in the caller's key.
func borrowModes(f *mir.Function, known map[hir.SymbolID][]string) []string {
	if len(f.UnsafeOperations) != 0 || len(f.Resources) != 0 || f.DropGlueFor != (hir.Type{}) {
		return nil
	}
	hasBorrow := false
	for _, t := range f.ParameterTypes {
		if elem, _, ok := hir.BorrowElement(t); ok && scalarSize(elem) != 0 {
			hasBorrow = true
		}
	}
	if !hasBorrow {
		return nil
	}
	const (
		read   = 1
		write  = 2
		opaque = 4
	)
	modes := map[mir.LocalID]int{}
	copies := map[mir.LocalID][]mir.LocalID{}
	for _, block := range f.Blocks {
		t := block.Terminator
		if t.Kind == mir.TerminatorCall {
			if t.ForeignABI != "" {
				return nil
			}
			summary := known[t.Callee]
			for i, a := range t.Arguments {
				if a.Kind != mir.OperandLocal {
					continue
				}
				if i >= len(summary) {
					modes[a.Local] |= opaque
					continue
				}
				switch summary[i] {
				case "pending":
					continue
				case "readonly":
					modes[a.Local] |= read
				case "writeonly":
					modes[a.Local] |= write
				default:
					modes[a.Local] |= opaque
				}
			}
		}
		if t.ReturnValue.Kind == mir.OperandLocal {
			modes[t.ReturnValue.Local] |= opaque
		}
		for _, o := range t.SwitchOperands {
			if o.Kind == mir.OperandLocal {
				modes[o.Local] |= opaque
			}
		}
		for _, o := range block.Operations {
			for i, a := range o.Operands {
				if a.Kind != mir.OperandLocal {
					continue
				}
				switch {
				case o.Kind == mir.OperationAssign:
					copies[o.DestinationLocal] = append(copies[o.DestinationLocal], a.Local)
				case o.Kind == mir.OperationUnary && o.Operator == "*":
					modes[a.Local] |= read
				case o.Kind == mir.OperationDerefStore && i == 0:
					modes[a.Local] |= write
				default:
					modes[a.Local] |= opaque
				}
			}
		}
	}
	queue := make([]mir.LocalID, 0, len(modes))
	for id := range modes {
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, src := range copies[id] {
			if next := modes[src] | modes[id]; next != modes[src] {
				modes[src] = next
				queue = append(queue, src)
			}
		}
	}
	result := make([]string, len(f.Parameters))
	for i, t := range f.ParameterTypes {
		elem, mutable, ok := hir.BorrowElement(t)
		if !ok || scalarSize(elem) == 0 {
			continue
		}
		switch modes[f.Parameters[i]] {
		case read:
			result[i] = "readonly"
		case write:
			if mutable {
				result[i] = "writeonly"
			}
		}
	}
	return result
}

// Schedule acyclic callees first, then solve remaining recursive components together.
func propagateAccess(functions []mir.Function, known map[hir.SymbolID][]string) {
	parents := map[hir.SymbolID][]int{}
	pending := make([]int, len(functions))
	var ready []int
	for i, f := range functions {
		if len(known[f.Symbol]) == 0 {
			continue
		}
		for _, block := range f.Blocks {
			t := block.Terminator
			if t.Kind == mir.TerminatorCall && len(known[t.Callee]) != 0 {
				parents[t.Callee] = append(parents[t.Callee], i)
				pending[i]++
			}
		}
		if pending[i] == 0 {
			ready = append(ready, i)
		}
	}
	for len(ready) > 0 {
		i := ready[0]
		ready = ready[1:]
		f := &functions[i]
		known[f.Symbol] = borrowModes(f, known)
		for _, j := range parents[f.Symbol] {
			pending[j]--
			if pending[j] == 0 {
				ready = append(ready, j)
			}
		}
	}

	// Pending is an internal bottom element. Only publish after convergence.
	// An unknown/foreign/escaping edge remains opaque, even inside a cycle.
	var work []int
	for i, n := range pending {
		if n > 0 {
			work = append(work, i)
		}
	}
	if len(work) == 0 {
		return
	}
	trial := maps.Clone(known)
	queued := make([]bool, len(functions))
	budget := 0
	for _, i := range work {
		f := &functions[i]
		queued[i] = true
		modes := make([]string, len(f.Parameters))
		for j, t := range f.ParameterTypes {
			if elem, _, ok := hir.BorrowElement(t); ok && scalarSize(elem) != 0 {
				modes[j] = "pending"
			}
		}
		trial[f.Symbol] = modes
		budget += len(f.Blocks) + 1
	}
	budget *= 12
	for len(work) > 0 {
		i := work[0]
		work = work[1:]
		queued[i] = false
		f := &functions[i]
		budget -= len(f.Blocks) + 1
		if budget < 0 {
			return
		}
		next := borrowModes(f, trial)
		if slices.Equal(next, trial[f.Symbol]) {
			continue
		}
		trial[f.Symbol] = next
		for _, j := range parents[f.Symbol] {
			if !queued[j] {
				queued[j] = true
				work = append(work, j)
			}
		}
	}
	for i, n := range pending {
		if n > 0 {
			sym := functions[i].Symbol
			known[sym] = trial[sym]
		}
	}
}
