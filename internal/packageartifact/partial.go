package packageartifact

import (
	"context"
	"fmt"
	"reflect"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/packagegraph"
)

// PartialBodies is an opaque selection of package, module or specialization bodies.
// Its callback runs after lowering current declarations, before lowering misses.
type PartialBodies struct {
	allowInline bool
	discard     func() bool
	orders      [][]int
	owner       hir.PackageID
	source      string
	function    string
	descriptor  ContextDescriptor
	bodies      []StableBodyArtifact
}

func (group PartialBodies) Discard() {
	if group.discard != nil {
		group.discard()
	}
}

func (lookup StableLookup) Retain(owner hir.PackageID, coord packagegraph.CoordinateID) PartialBodies {
	a := lookup.compilation.MIR
	if lookup.Status != LookupHit || lookup.discard == nil || a.Coordinate != coord {
		return PartialBodies{}
	}
	return PartialBodies{allowInline: true, discard: lookup.discard, owner: owner, descriptor: a.Context, bodies: a.Functions, orders: lookup.compilation.LocalOrder}
}

func ReuseBodies(ctx context.Context, live hir.Package, hits []PartialBodies, coords map[hir.PackageID]packagegraph.CoordinateID) mir.BodyReuse {
	return func(declarations mir.Program) (map[hir.SymbolID]mir.Function, error) {
		if len(live.StateLayouts)+len(live.StateTransactions) != 0 {
			return nil, fmt.Errorf("state requires full lowering")
		}
		type group struct {
			owner    hir.PackageID
			source   string
			function string
		}
		selected := map[group]bool{}
		inline := map[group]bool{}
		hasFunctions := false
		for _, hit := range hits {
			hasFunctions = hasFunctions || hit.function != ""
			key := group{hit.owner, hit.source, hit.function}
			if selected[key] || len(hit.bodies) == 0 {
				return nil, fmt.Errorf("invalid cached group")
			}
			selected[key] = true
			if hit.allowInline {
				inline[key] = true
			}
		}
		symbols := map[FunctionID]hir.SymbolID{}
		bindings := map[hir.SymbolID]FunctionID{}
		expected := map[FunctionID]group{}
		liveFns := map[FunctionID]*hir.Function{}
		for _, m := range live.Modules {
			g := group{owner: m.Package}
			if !selected[g] {
				g.source = m.SourcePath
			}
			for i := range m.Functions {
				f := &m.Functions[i]
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				sig := mir.Function{Name: hir.QualifiedModulePath(m.Package, m.Path) + "::" + f.Name, Span: f.Span, Effects: f.Effects, ResultType: f.ResultType, DropGlueFor: f.DropGlueFor}
				for _, p := range f.Parameters {
					sig.ParameterTypes = append(sig.ParameterTypes, p.Type)
				}
				d, err := DescribeFunction(sig, coords)
				if err != nil {
					return nil, err
				}
				id, err := ComputeFunctionID(d)
				if err != nil {
					return nil, err
				}
				if _, dup := symbols[id]; dup {
					return nil, fmt.Errorf("duplicate function identity")
				}
				symbols[id] = f.Symbol
				bindings[f.Symbol] = id
				target := g
				if hasFunctions && !selected[target] {
					target = group{owner: m.Package, function: f.Name}
				}
				if selected[target] {
					if f.InlineBody != "" && !inline[target] || f.ClosureTarget != nil {
						return nil, fmt.Errorf("special body requires full lowering")
					}
					expected[id] = target
					liveFns[id] = f
				}
			}
		}
		current, err := DescribeContext(declarations, coords, bindings)
		if err != nil {
			return nil, err
		}
		descriptors := []ContextDescriptor{current}
		for _, hit := range hits {
			descriptors = append(descriptors, hit.descriptor)
		}
		merged, err := MergeContextDescriptors(descriptors)
		if err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(merged, current) {
			return nil, fmt.Errorf("cached declarations absent from current program")
		}
		foreign, err := indexForeignContext(declarations, coords)
		if err != nil {
			return nil, err
		}
		retained := map[hir.SymbolID]mir.Function{}
		for _, hit := range hits {
			local, err := foreign.symbolsFor(hit.descriptor)
			if err != nil {
				return nil, err
			}
			scope := &bodyContext{descriptor: hit.descriptor, maxBytes: 8 << 20}
			if len(hit.orders) != len(hit.bodies) {
				return nil, fmt.Errorf("missing local order")
			}
			for i, body := range hit.bodies {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if g, ok := expected[body.ID]; !ok || g != (group{hit.owner, hit.source, hit.function}) || body.Package != coords[hit.owner] {
					return nil, fmt.Errorf("unexpected cached signature")
				}
				delete(expected, body.ID)
				if err := ValidateStableBody(body); err != nil {
					return nil, err
				}
				fn, err := rebindValidatedStableBodyInContext(body, scope, coords, symbols, local, 1)
				if err != nil {
					return nil, err
				}
				if uint64(len(hit.orders[i])) != body.LocalCount {
					return nil, fmt.Errorf("wrong local count")
				}
				if fn.InlineBody != liveFns[body.ID].InlineBody {
					return nil, fmt.Errorf("cached inline body changed")
				}
				if err := restoreOrder(&fn, liveFns[body.ID], hit.orders[i]); err != nil {
					return nil, err
				}
				retained[fn.Symbol] = fn
			}
		}
		if len(expected) != 0 {
			return nil, fmt.Errorf("incomplete cached group")
		}
		return retained, nil
	}
}
