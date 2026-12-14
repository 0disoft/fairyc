package semantic

import (
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/parallel"
	"github.com/0disoft/fairyc/internal/syntax"
)

type scopeCaptures struct {
	kind   parallel.JobKind
	owners map[hir.SymbolID]parallel.CaptureMode
}

func (c *typeChecker) checkSpawn(call *ast.Expression, checked *hir.Expression, scope *scopeCaptures) {
	reject := func(reason string) { c.analyzer.addUnsupported(c.module.file.Path, call.Span, "parallel: "+reason) }
	if checked == nil || checked.Type == hir.TypeInvalid {
		return
	}
	if checked.Kind == hir.ExpressionMemory && strings.HasPrefix(checked.Operator, "atomic_local::fetch_add.") && len(checked.Children) == 2 && checked.Children[1].Kind == hir.ExpressionLiteral {
		if scope.kind == parallel.Call {
			reject("atomic jobs require their own scope")
			return
		}
		scope.kind = parallel.AtomicAdd
		checked.Parallel = &parallel.Job{Position: *call.Parallel, Kind: parallel.AtomicAdd, Capture: parallel.Atomic}
		return
	}
	if scope.kind == parallel.AtomicAdd {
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
	var capture parallel.CaptureMode
	switch mode {
	case "&", "&mut":
		capture = parallel.View
		if mode == "&mut" {
			capture = parallel.Edit
		}
		if !hir.FixedArrayScalarElement(sym.typ) {
			reject("only scalar storage may be borrowed")
			return
		}
	case "move":
		capture = parallel.Move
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
	if previous, ok := scope.owners[sym.id]; ok && (previous != parallel.View || capture != parallel.View) {
		reject("overlapping exclusive or moved capture " + sym.name)
		return
	}
	scope.kind = parallel.Call
	if scope.owners == nil {
		scope.owners = map[hir.SymbolID]parallel.CaptureMode{}
	}
	scope.owners[sym.id] = capture
	checked.Parallel = &parallel.Job{Position: *call.Parallel, Kind: parallel.Call, Capture: capture}
}
