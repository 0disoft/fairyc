package packageartifact

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/packagegraph"
)

// LowerMissing rebuilds current symbols from checked signatures, lowers only
// misses, then verifies the combined program. Never expose an open MIR slice.
func LowerMissing(ctx context.Context, live hir.Package, hits map[hir.PackageID]StableLookup, coords map[hir.PackageID]packagegraph.CoordinateID) (mir.Program, error) {
	var empty mir.Program
	if len(live.StateLayouts)+len(live.StateTransactions) != 0 {
		return empty, fmt.Errorf("state requires full lowering")
	}
	input := live
	input.Modules = slices.Clone(live.Modules)
	symbols := map[FunctionID]hir.SymbolID{}
	expected := map[FunctionID]hir.PackageID{}
	for i := range input.Modules {
		m := &input.Modules[i]
		if len(m.Resources)+len(m.Structs)+len(m.Enums)+len(m.ForeignFunctions) != 0 {
			return empty, fmt.Errorf("aggregate context requires full lowering")
		}
		_, cached := hits[m.Package]
		for _, f := range m.Functions {
			if f.InlineBody != "" || f.ClosureTarget != nil {
				return empty, fmt.Errorf("special body requires full lowering")
			}
			sig := mir.Function{Name: hir.QualifiedModulePath(m.Package, m.Path) + "::" + f.Name, Span: f.Span, Effects: f.Effects, ResultType: f.ResultType}
			for _, p := range f.Parameters {
				sig.ParameterTypes = append(sig.ParameterTypes, p.Type)
			}
			d, err := DescribeFunction(sig, coords)
			if err != nil {
				return empty, err
			}
			id, err := ComputeFunctionID(d)
			if err != nil {
				return empty, err
			}
			if _, dup := symbols[id]; dup {
				return empty, fmt.Errorf("duplicate function identity")
			}
			symbols[id] = f.Symbol
			if cached {
				expected[id] = m.Package
			}
		}
		if cached {
			m.Functions = nil
		}
	}
	program, err := mir.LowerContext(ctx, input)
	if err != nil {
		return empty, err
	}
	for owner, hit := range hits {
		a := hit.compilation.MIR
		if hit.Status != LookupHit || hit.discard == nil || a.Coordinate != coords[owner] {
			return empty, fmt.Errorf("invalid partial hit")
		}
		for _, body := range a.Functions {
			if err := ctx.Err(); err != nil {
				return empty, err
			}
			if pkg, ok := expected[body.ID]; !ok || pkg != owner {
				return empty, fmt.Errorf("unexpected cached signature")
			}
			delete(expected, body.ID)
			fn, err := RebindStableBody(body, a.Context, empty, coords, symbols, 1, 8<<20)
			if err != nil {
				return empty, err
			}
			// Preserve the whole-program expansion budget enforced in mir.LowerContext.
			for _, block := range fn.Blocks {
				for _, op := range block.Operations {
					if op.Kind == mir.OperationArrayConstruct {
						return empty, fmt.Errorf("array expansion requires full lowering")
					}
				}
			}
			program.Functions = append(program.Functions, fn)
		}
	}
	if len(expected) != 0 {
		return empty, fmt.Errorf("incomplete package")
	}
	slices.SortFunc(program.Functions, func(a, b mir.Function) int { return strings.Compare(a.Name, b.Name) })
	if failures := mir.Verify(program); len(failures) > 0 {
		return empty, failures[0]
	}
	return program, nil
}
