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
	Function  string          `json:"function"`
	Profile   string          `json:"profile"`
	Effects   []hir.Effect    `json:"effects"`
	Forbidden hir.Effect      `json:"forbidden,omitempty"`
	Path      []string        `json:"path,omitempty"`
	Trace     []ExecutionSite `json:"-"`
	Span      hir.Span        `json:"-"`
}

func (s ExecutionSummary) Message() string {
	return fmt.Sprintf("execution contract %s: %s via %s", s.Profile, s.Forbidden, strings.Join(s.Path, " -> "))
}

const (
	unknown   hir.Effect = "unknown"
	floating  hir.Effect = "fp-or-vector"
	recursive hir.Effect = "recursion"
)

// ExecutionSite retains the original MIR location, including implicit cleanup.
type ExecutionSite struct {
	Role string
	Span hir.Span
}
type executionEdge struct {
	node *executionNode
	site ExecutionSite
}
type executionNode struct {
	fn       *Function
	callers  []executionEdge
	outgoing []executionEdge
	callees  int
	via      map[hir.Effect]executionEdge
}

// ExecutionReports propagates each cost once per edge, including implicit
// cleanup edges. A first witness is retained without enumerating call paths.
func ExecutionReports(p Program) []ExecutionSummary {
	return executionReports(p, nil)
}

func executionReports(p Program, observe func(*Function, hir.SymbolID, ExecutionSite)) []ExecutionSummary {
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
		n := &executionNode{fn: f, via: map[hir.Effect]executionEdge{}}
		nodes[f.Symbol] = n
		order = append(order, n)
	}
	foreign := map[hir.SymbolID]*ForeignFunction{}
	for i := range p.ForeignFunctions {
		f := &p.ForeignFunctions[i]
		foreign[f.Symbol] = f
	}
	resources := NewDropIndex(p.ResourceTypes)
	type fact struct {
		node *executionNode
		cost hir.Effect
	}
	var work []fact
	add := func(n *executionNode, c hir.Effect, via *executionNode, site ExecutionSite) {
		if _, seen := n.via[c]; !seen {
			n.via[c] = executionEdge{via, site}
			work = append(work, fact{n, c})
		}
	}
	var leaves []*executionNode
	for _, n := range order {
		f := n.fn
		origin := ExecutionSite{"execution-origin", f.Span}
		for _, e := range f.Effects {
			add(n, e, nil, origin)
		}
		if HasParallel(f) {
			add(n, hir.EffectWait, nil, origin)
		}
		checkType := func(t hir.Type) {
			if hir.IsFloatScalar(t) || hir.IsSIMD(t) {
				add(n, floating, nil, origin)
			}
		}
		checkType(f.ResultType)
		for _, t := range f.ParameterTypes {
			checkType(t)
		}
		link := func(id hir.SymbolID, site ExecutionSite) {
			if observe != nil {
				observe(f, id, site)
			}
			if to := nodes[id]; to != nil {
				to.callers = append(to.callers, executionEdge{n, site})
				n.outgoing = append(n.outgoing, executionEdge{to, site})
				n.callees++
				return
			}
			// A declaration alone cannot prove what a linked host function does.
			ext := foreign[id]
			if ext == nil {
				add(n, unknown, nil, site)
				return
			}
			witness := &executionNode{fn: &Function{Name: ext.Name}}
			add(n, unknown, witness, site)
			for _, e := range ext.ExecutionEffects {
				add(n, e, witness, site)
			}
			// These runtime boundaries can allocate or release heap storage.
			// Matching a name never grants trust: unknown remains in the set.
			switch ext.LinkName {
			case "malloc", "calloc", "realloc", "free", "fy_std_arena_drop_v0",
				"fy_private_vector_allocator_new_v1", "fy_private_vector_allocator_drop_v1",
				"fy_private_vector_allocator_reset_v1", "fy_private_vector_allocator_resize_v1",
				"fy_std_buffer_reserve_v0", "fy_std_buffer_append_v0", "fy_std_buffer_resize_zeroed_v0",
				"fy_std_buffer_drop_v0", "fy_std_string_drop_storage_v0", "fy_std_cstring_drop_storage_v0":
				add(n, hir.EffectAlloc, witness, site)
			}
		}
		drop := resources.Walker(f, link)
		for _, b := range f.Blocks {
			for _, op := range b.Operations {
				origin.Span = op.Span
				checkType(op.Type)
				checkType(op.OwnerType)
				for _, arg := range op.Operands {
					checkType(arg.Type)
				}
				switch op.Kind {
				case OperationRegionPlace, OperationRegionReset:
					add(n, hir.EffectAlloc, nil, origin)
				case OperationDrop:
					drop(op.Symbol, op.Span)
				case OperationAssembly, OperationCCallback:
					add(n, unknown, nil, origin)
				case OperationMemory:
					switch {
					case strings.HasPrefix(op.Operator, "volatile_"):
						add(n, hir.EffectDevice, nil, origin)
					case op.Operator == "thread::sum":
						add(n, hir.EffectWait, nil, origin)
					}
				}
			}
			switch t := b.Terminator; t.Kind {
			case TerminatorCall:
				link(t.Callee, ExecutionSite{"execution-call", t.Span})
			case TerminatorClosureCall:
				add(n, unknown, nil, ExecutionSite{"execution-indirect", t.Span})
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
			caller.node.callees--
			if caller.node.callees == 0 {
				leaves = append(leaves, caller.node)
			}
		}
	}
	for _, n := range order {
		if n.callees > 0 {
			// Follow the first edge surviving leaf removal, including the
			// edge that closes the cycle. Never follow a pruned branch.
			for _, edge := range n.outgoing {
				if edge.node.callees > 0 {
					add(n, recursive, edge.node, edge.site)
					break
				}
			}
		}
	}
	for len(work) > 0 {
		v := work[0]
		work = work[1:]
		for _, caller := range v.node.callers {
			add(caller.node, v.cost, v.node, caller.site)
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
			var visited map[*executionNode]bool
			if cost == recursive {
				visited = make(map[*executionNode]bool)
			}
			for at := n; at != nil; {
				r.Path = append(r.Path, at.fn.Name)
				if visited != nil {
					if visited[at] {
						break
					}
					visited[at] = true
				}
				edge := at.via[cost]
				if edge.site.Span.EndByte > edge.site.Span.StartByte && (edge.site.Span != r.Span || edge.site.Role != "execution-origin") {
					r.Trace = append(r.Trace, edge.site)
				}
				at = edge.node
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

// DropIndex shares implicit cleanup edges between effects and target checks.
type DropIndex map[hir.Type]*ResourceType

func NewDropIndex(types []ResourceType) DropIndex {
	index := DropIndex{}
	for i := range types {
		index[types[i].Type] = &types[i]
	}
	return index
}

// Walker reports each reachable cleanup type once per function.
func (resources DropIndex) Walker(f *Function, link func(hir.SymbolID, ExecutionSite)) func(hir.SymbolID, hir.Span) {
	locals := map[hir.SymbolID]hir.Type{}
	for _, r := range f.Resources {
		locals[r.Symbol] = r.Type
	}
	seen := map[hir.Type]bool{}
	var drop func(hir.Type, hir.Span)
	drop = func(t hir.Type, span hir.Span) {
		if seen[t] {
			return
		}
		seen[t] = true
		if r := resources[t]; r != nil {
			if r.DropSymbol != hir.NoSymbol {
				link(r.DropSymbol, ExecutionSite{"execution-drop", span})
			}
			for _, field := range r.Fields {
				drop(field.Type, span)
			}
		} else if v, ok := hir.OptionElement(t); ok {
			drop(v, span)
		} else if a, b, ok := hir.ResultElements(t); ok {
			drop(a, span)
			drop(b, span)
		}
	}

	return func(id hir.SymbolID, span hir.Span) { drop(locals[id], span) }
}
