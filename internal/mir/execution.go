package mir

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
)

// ExecutionSummary records conservative upper bounds, including declared costs
// that a caller must honor even when a particular body does less.
type ExecutionSummary struct {
	Function  string       `json:"function"`
	Profile   string       `json:"profile"`
	Effects   []hir.Effect `json:"effects"`
	Forbidden hir.Effect   `json:"forbidden,omitempty"`
	Path      []string     `json:"path,omitempty"`
	Span      hir.Span     `json:"-"`
}

func (s ExecutionSummary) Message() string {
	return fmt.Sprintf("execution contract %s: %s via %s", s.Profile, s.Forbidden, strings.Join(s.Path, " -> "))
}

const (
	unknown   hir.Effect = "unknown"
	floating  hir.Effect = "fp-or-vector"
	recursive hir.Effect = "recursion"
)

type executionNode struct {
	fn      *Function
	callers []*executionNode
	callees int
	via     map[hir.Effect]*executionNode
}

// ExecutionReports propagates each cost once per edge, including implicit
// cleanup edges. A first witness is retained without enumerating call paths.
func ExecutionReports(p Program) []ExecutionSummary {
	enabled := false
	for i := range p.Functions {
		if p.Functions[i].Execution != "" {
			enabled = true
			break
		}
	}
	if !enabled {
		return nil
	}
	nodes := map[hir.SymbolID]*executionNode{}
	order := make([]*executionNode, 0, len(p.Functions))
	for i := range p.Functions {
		f := &p.Functions[i]
		n := &executionNode{fn: f, via: map[hir.Effect]*executionNode{}}
		nodes[f.Symbol] = n
		order = append(order, n)
	}
	foreign := map[hir.SymbolID]*ForeignFunction{}
	for i := range p.ForeignFunctions {
		f := &p.ForeignFunctions[i]
		foreign[f.Symbol] = f
	}
	resources := map[hir.Type]*ResourceType{}
	for i := range p.ResourceTypes {
		r := &p.ResourceTypes[i]
		resources[r.Type] = r
	}
	type fact struct {
		node *executionNode
		cost hir.Effect
	}
	var work []fact
	add := func(n *executionNode, c hir.Effect, via *executionNode) {
		if _, seen := n.via[c]; !seen {
			n.via[c] = via
			work = append(work, fact{n, c})
		}
	}
	var leaves []*executionNode
	for _, n := range order {
		f := n.fn
		for _, e := range f.Effects {
			add(n, e, nil)
		}
		if HasParallel(f) {
			add(n, hir.EffectWait, nil)
		}
		checkType := func(t hir.Type) {
			if hir.IsFloatScalar(t) || hir.IsSIMD(t) {
				add(n, floating, nil)
			}
		}
		checkType(f.ResultType)
		for _, t := range f.ParameterTypes {
			checkType(t)
		}
		link := func(id hir.SymbolID) {
			if to := nodes[id]; to != nil {
				to.callers = append(to.callers, n)
				n.callees++
				return
			}
			// A declaration alone cannot prove what a linked host function does.
			ext := foreign[id]
			if ext == nil {
				add(n, unknown, nil)
				return
			}
			witness := &executionNode{fn: &Function{Name: ext.Name}}
			add(n, unknown, witness)
			for _, e := range ext.ExecutionEffects {
				add(n, e, witness)
			}
			// These runtime boundaries can allocate or release heap storage.
			// Matching a name never grants trust: unknown remains in the set.
			switch ext.LinkName {
			case "malloc", "calloc", "realloc", "free", "fy_std_arena_drop_v0",
				"fy_private_vector_allocator_new_v1", "fy_private_vector_allocator_drop_v1",
				"fy_private_vector_allocator_reset_v1", "fy_private_vector_allocator_resize_v1",
				"fy_std_buffer_reserve_v0", "fy_std_buffer_append_v0", "fy_std_buffer_resize_zeroed_v0",
				"fy_std_buffer_drop_v0", "fy_std_string_drop_storage_v0", "fy_std_cstring_drop_storage_v0":
				add(n, hir.EffectAlloc, witness)
			}
		}
		locals := map[hir.SymbolID]hir.Type{}
		for _, r := range f.Resources {
			locals[r.Symbol] = r.Type
		}
		seen := map[hir.Type]bool{}
		var drop func(hir.Type)
		drop = func(t hir.Type) {
			if seen[t] {
				return
			}
			seen[t] = true
			if r := resources[t]; r != nil {
				if r.DropSymbol != hir.NoSymbol {
					link(r.DropSymbol)
				}
				for _, field := range r.Fields {
					drop(field.Type)
				}
			} else if v, ok := hir.OptionElement(t); ok {
				drop(v)
			} else if a, b, ok := hir.ResultElements(t); ok {
				drop(a)
				drop(b)
			}
		}
		for _, b := range f.Blocks {
			for _, op := range b.Operations {
				checkType(op.Type)
				checkType(op.OwnerType)
				for _, arg := range op.Operands {
					checkType(arg.Type)
				}
				switch op.Kind {
				case OperationRegionPlace, OperationRegionReset:
					add(n, hir.EffectAlloc, nil)
				case OperationDrop:
					drop(locals[op.Symbol])
				case OperationAssembly, OperationCCallback:
					add(n, unknown, nil)
				case OperationMemory:
					switch {
					case strings.HasPrefix(op.Operator, "volatile_"):
						add(n, hir.EffectDevice, nil)
					case op.Operator == "thread::sum":
						add(n, hir.EffectWait, nil)
					}
				}
			}
			switch t := b.Terminator; t.Kind {
			case TerminatorCall:
				link(t.Callee)
			case TerminatorClosureCall:
				add(n, unknown, nil)
			}
		}
		if n.callees == 0 {
			leaves = append(leaves, n)
		}
	}
	// Remove leaf callees until only nodes reaching a cycle remain.
	for len(leaves) > 0 {
		leaf := leaves[0]
		leaves = leaves[1:]
		for _, caller := range leaf.callers {
			caller.callees--
			if caller.callees == 0 {
				leaves = append(leaves, caller)
			}
		}
	}
	for _, n := range order {
		if n.callees > 0 {
			add(n, recursive, nil)
		}
	}
	for len(work) > 0 {
		v := work[0]
		work = work[1:]
		for _, caller := range v.node.callers {
			add(caller, v.cost, v.node)
		}
	}
	var reports []ExecutionSummary
	for _, n := range order {
		f := n.fn
		if f.Execution == "" {
			continue
		}
		r := ExecutionSummary{Function: f.Name, Profile: f.Execution, Span: f.Span, Effects: []hir.Effect{}}
		for cost := range n.via {
			r.Effects = append(r.Effects, cost)
		}
		slices.Sort(r.Effects)
		for _, cost := range r.Effects {
			if executionAllowed(f, cost) {
				continue
			}
			r.Forbidden = cost
			for at := n; at != nil; at = at.via[cost] {
				r.Path = append(r.Path, at.fn.Name)
			}
			break
		}
		reports = append(reports, r)
	}
	return reports
}

func executionAllowed(f *Function, e hir.Effect) bool {
	if f.Execution == "private" {
		return true
	}
	if hir.ExecutionEffect(e) && !slices.Contains(f.Effects, e) {
		return false
	}
	switch f.Execution {
	case "public":
		return true
	case "kernel.irq":
		return e == hir.EffectDevice
	case "frame.update", "frame.submit":
		return e == floating || e == recursive || e == hir.EffectSubmit && f.Execution == "frame.submit"
	}
	return false
}
