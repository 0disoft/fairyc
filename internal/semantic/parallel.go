package semantic

import (
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/parallel"
	"github.com/0disoft/fairyc/internal/syntax"
)

type scopeCaptures struct {
	owners  map[hir.SymbolID][]parallel.Argument
	pending map[hir.SymbolID]bool
}

func (c *typeChecker) checkSpawn(call *ast.Expression, checked *hir.Expression, scope *scopeCaptures, binding *symbol) {
	reject := func(reason string) { c.analyzer.addUnsupported(c.module.file.Path, call.Span, "parallel: "+reason) }
	if call.Parallel.Begin {
		*scope = scopeCaptures{map[hir.SymbolID][]parallel.Argument{}, map[hir.SymbolID]bool{}}
	}
	if checked == nil || checked.Type == hir.TypeInvalid || scope.owners == nil {
		return
	}
	if binding != nil {
		if !hir.FixedArrayScalarElement(checked.Type) || checked.Kind != hir.ExpressionCall {
			reject("bind only a scalar worker result")
			return
		}
		scope.pending[binding.id] = true
	}
	if checked.Kind == hir.ExpressionMemory {
		name, _, _ := strings.Cut(checked.Operator, ".")
		kind := parallel.AtomicKind(name)
		if kind == 0 || len(checked.Children) < 2 {
			reject("expected a local atomic update")
			return
		}
		for _, v := range checked.Children[1:] {
			if v.Kind != hir.ExpressionLiteral {
				reject("atomic jobs require literal operands")
				return
			}
		}
		checked.Parallel = &parallel.Job{Position: *call.Parallel, Kind: kind, Capture: parallel.Atomic}
		return
	}
	if checked.Kind != hir.ExpressionCall || checked.ForeignABI != "" || len(call.Children) < 2 || len(call.Children) != len(checked.Children) || call.Children[0].Kind != syntax.KindPath || binding == nil && checked.Type != hir.TypeVoid {
		reject("expected an internal worker call and a binding for any result")
		return
	}
	if callee := c.analyzer.resolved[call.Children[0]]; callee != nil && callee.function != nil {
		for _, attr := range callee.function.Attributes {
			if attr.Name == "cpu" {
				reject("spawn requires a baseline worker")
				return
			}
		}
	}
	job := &parallel.Job{Position: *call.Parallel, Kind: parallel.Call}
	for i, arg := range call.Children[1:] {
		value := &checked.Children[i+1]
		a := parallel.Argument{Mode: parallel.Copy}
		if arg.Kind == syntax.KindLiteral && hir.FixedArrayScalarElement(value.Type) {
			job.Args = append(job.Args, a)
			continue
		}
		mode := arg.Cooked
		if arg.Kind == syntax.KindPrefix && len(arg.Children) == 1 {
			mode = arg.Text
			arg = arg.Children[0]
		}
		var selection *ast.Expression
		if arg.Kind == syntax.KindSlice && len(arg.Children) == 3 {
			selection = arg
			arg = arg.Children[0]
			if root := arrayFieldRoot(arg); root != nil {
				arg = root
			}
		}
		sym := c.analyzer.resolved[arg]
		if arg.Kind != syntax.KindPath || sym == nil || sym.atomicLocal {
			reject("expected a named capture, scalar literal or array range")
			return
		}
		if scope.pending[sym.id] {
			reject("result " + sym.name + " is unavailable until join")
			return
		}
		if selection != nil && mode == "" && sym.kind == "parameter" {
			if _, ok := hir.IndexedViewElement(sym.typ); ok {
				mode = "&"
				if hir.MutableIndexedView(sym.typ) {
					mode = "&mut"
				}
			}
		}
		switch mode {
		case "&", "&mut":
			a.Mode = parallel.View
			if mode == "&mut" {
				a.Mode = parallel.Edit
			}
			if selection != nil {
				if !c.parallelRange(sym, selection, value, &a) {
					reject("expected a nonempty array or slice range, or complementary ranges at a usize parameter")
					return
				}
				// The adapter narrows the descriptor before enqueue. No slicing
				// branch may interrupt a partially constructed scope.
				original := value.Span
				*value = value.Children[0]
				value.Span = original
			} else if !hir.FixedArrayScalarElement(sym.typ) {
				reject("use a scalar borrow or an explicit array range")
				return
			}
		case "move":
			a.Mode = parallel.Move
			r := c.analyzer.resourceTypes[sym.typ]
			if r == nil || selection != nil {
				reject("move requires an owned resource")
				return
			}
			for _, field := range r.orderedFields {
				if !hir.FixedArrayScalarElement(field.typ) {
					reject("resource has an unverified field or external handle")
					return
				}
			}
		default:
			if selection != nil || !hir.FixedArrayScalarElement(sym.typ) || value.Kind != hir.ExpressionPath {
				reject("copy requires a named scalar")
				return
			}
		}
		for _, previous := range scope.owners[sym.id] {
			if a.Conflicts(previous) {
				reject("overlapping exclusive or moved capture " + sym.name)
				return
			}
		}
		scope.owners[sym.id] = append(scope.owners[sym.id], a)
		job.Args = append(job.Args, a)
	}
	job.Capture = job.Args[0].Mode
	checked.Parallel = job
}

func (c *typeChecker) parallelRange(sym *symbol, sel *ast.Expression, value *hir.Expression, a *parallel.Argument) bool {
	if value.Kind != hir.ExpressionViewSlice || len(value.Children) != 3 {
		return false
	}
	ownerType := sym.typ
	if arrayFieldRoot(sel.Children[0]) != nil {
		view := value.Children[0]
		if view.Kind != hir.ExpressionArrayViewBorrow || len(view.Children) != 1 {
			return false
		}
		addr := view.Children[0]
		ownerType, _, _ = hir.BorrowElement(addr.Type)
		for addr.Kind == hir.ExpressionFieldBorrow && len(addr.Children) == 1 {
			a.Fields = append(a.Fields, addr.Operator)
			addr = addr.Children[0]
		}
		if len(a.Fields) == 0 || addr.Kind != hir.ExpressionPrefix || len(addr.Children) != 1 || addr.Children[0].Symbol != sym.id {
			return false
		}
	}
	elem, n, ok := hir.FixedArrayParts(ownerType)
	if ok {
		if value.Children[0].Kind != hir.ExpressionArrayViewBorrow {
			return false
		}
	} else {
		elem, ok = hir.IndexedViewElement(sym.typ)
		if !ok || sym.kind != "parameter" || value.Children[0].Kind != hir.ExpressionPath {
			return false
		}
		a.Slice = true
	}
	if !hir.FixedArrayScalarElement(elem) {
		return false
	}
	a.Range = true
	lo, hi := sel.Children[1], sel.Children[2]
	if lo.Kind == syntax.KindPath || hi.Kind == syntax.KindPath {
		pivot := hi
		if lo.Kind == syntax.KindPath {
			if hi.Kind != syntax.KindOmitBound {
				return false
			}
			pivot = lo
			a.Right = true
		} else if lo.Kind != syntax.KindOmitBound {
			return false
		}
		cut := c.analyzer.resolved[pivot]
		if cut == nil || cut.typ != hir.TypeUSize || cut.mutable || cut.atomicLocal {
			return false
		}
		for i, p := range c.hir.Parameters {
			if p.Symbol == cut.id {
				a.Split = i + 1
				return true
			}
		}
		return false
	}
	bound := func(x *ast.Expression, fallback uint64) (uint64, bool) {
		if x.Kind == syntax.KindOmitBound {
			return fallback, true
		}
		v, err := strconv.ParseUint(x.Text, 10, 64)
		return v, x.Kind == syntax.KindLiteral && err == nil
	}
	start, l := bound(lo, 0)
	end, h := bound(hi, n)
	if !l || !h || start >= end || !a.Slice && end > n {
		return false
	}
	a.Start, a.End = start, end
	return true
}
