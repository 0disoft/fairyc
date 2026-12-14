package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
	"strings"
)

func (c *typeChecker) checkSpawn(call *ast.Expression, checked *hir.Expression, seen map[hir.SymbolID]string) {
	reject := func(reason string) { c.analyzer.addUnsupported(c.module.file.Path, call.Span, "parallel: "+reason) }
	if checked == nil || checked.Type == hir.TypeInvalid {
		return
	}
	if checked.Kind == hir.ExpressionMemory && strings.HasPrefix(checked.Operator, "atomic_local::fetch_add.") && len(checked.Children) == 2 && checked.Children[1].Kind == hir.ExpressionLiteral {
		if len(seen) > 0 && seen[hir.NoSymbol] != "atomic" {
			reject("atomic jobs require their own scope")
			return
		}
		seen[hir.NoSymbol] = "atomic"
		checked.Cooked = call.Cooked
		return
	}
	if seen[hir.NoSymbol] == "atomic" {
		reject("atomic jobs require their own scope")
		return
	}
	if checked.Kind != hir.ExpressionCall || checked.ForeignABI != "" || checked.Type != hir.TypeVoid || len(call.Children) != 2 || call.Children[0].Kind != syntax.KindPath || len(checked.Children) != 2 {
		reject("spawn requires an internal void call with one named capture")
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
	arg := call.Children[1]
	mode := arg.Cooked
	if arg.Kind == syntax.KindPrefix && len(arg.Children) == 1 {
		mode = arg.Text
		arg = arg.Children[0]
	}
	sym := c.analyzer.resolved[arg]
	if arg.Kind != syntax.KindPath || sym == nil || sym.atomicLocal {
		reject("expected a named view, edit or move capture")
		return
	}
	switch mode {
	case "&", "&mut":
		if !hir.FixedArrayScalarElement(sym.typ) {
			reject("only scalar storage may be borrowed")
			return
		}
	case "move":
		r := c.analyzer.resourceTypes[sym.typ]
		if r == nil {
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
		reject("use view, edit or explicit move")
		return
	}
	if previous := seen[sym.id]; previous != "" && (previous != "&" || mode != "&") {
		reject("overlapping exclusive or moved capture " + sym.name)
		return
	}
	seen[sym.id] = mode
	checked.Cooked = call.Cooked
}
