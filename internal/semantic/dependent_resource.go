package semantic

import (
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// The source annotation is a promise by the factory. Its client must keep
// the named owner alive until the child's cleanup has run.
func (c *typeChecker) dependentResult(fn *hir.Function, sym *symbol) {
	a := c.analyzer
	for _, attr := range c.function.Attributes {
		if attr.Name == "closes" {
			f := c.function
			// The ordinary by-value parameter cleanup must be the only operation.
			if !sym.closes && !f.Public && !f.Unsafe && f.Owner == "" && !f.SourceGeneric && len(f.TypeParameters) == 0 &&
				f.Body != nil && len(f.Body.Statements) == 0 && f.Body.Tail == nil && fn.ResultType == hir.TypeVoid &&
				len(attr.Arguments) == 1 && len(fn.Parameters) == 1 {
				p := fn.Parameters[0]
				if !p.Mutable && p.Name == attr.Arguments[0].Raw && a.resourceTypes[p.Type] != nil {
					sym.closes = true
					continue
				}
			}
			a.addUnsupported(c.module.file.Path, attr.Span, "@closes requires an empty private safe non-generic void function with one named resource parameter by value")
			continue
		}
		if attr.Name == "depends_on_path" {
			if !c.module.file.StrictOwnership || len(c.function.TypeParameters) != 0 || c.function.Owner != "" || !a.addParentPath(fn, sym, attr) {
				a.addUnsupported(c.module.file.Path, attr.Span, "@depends_on_path requires language 23, a distinct result payload path and shared resource parameters")
			}
			continue
		}
		if attr.Name != "depends_on" {
			continue
		}
		result := fn.ResultType
		if success, failure, ok := hir.ResultElements(result); ok && !a.isResource(failure) {
			result = success
		}
		// Concrete specializations have already substituted every type.
		concrete := len(c.function.TypeParameters) == 0
		if concrete && len(attr.Arguments) > 0 && len(sym.parentSlots) == 0 && a.resourceTypes[result] != nil {
			var slots []int
			var labels []string
			for _, arg := range attr.Arguments {
				for i, p := range fn.Parameters {
					if c.function.Owner != "" && i != 0 {
						break
					}
					elem, mutable, borrow := hir.BorrowElement(p.Type)
					if p.Name == arg.Raw && !p.Mutable && borrow && !mutable && a.resourceTypes[elem] != nil && !slices.Contains(slots, i) {
						slots = append(slots, i)
						labels = append(labels, strconv.Itoa(i))
						break
					}
				}
			}
			if len(slots) == len(attr.Arguments) {
				sym.parentSlots = slots
				fn.BorrowOrigin = "DependsOn(" + strings.Join(labels, ",") + ")"
				continue
			}
		}
		a.addUnsupported(c.module.file.Path, attr.Span, "@depends_on requires distinct shared resource parameters and a direct resource or Result resource return on a concrete function or shared receiver method")
	}
}

func (a *analyzer) dependentBinding(m *moduleScope, b *ast.Binding, env resourceEnvironment) []*symbol {
	e := b.Expression
	propagated := e != nil && e.Kind == syntax.KindPropagate && len(e.Children) == 1
	if propagated {
		e = e.Children[0]
	}
	if e == nil || e.Kind != syntax.KindCall || len(e.Children) == 0 {
		return nil
	}
	fn := a.callableForCall(e)
	if fn == nil || len(fn.parentSlots) == 0 {
		return nil
	}
	_, _, fallible := hir.ResultElements(fn.typ)
	if b.Name == "_" || (propagated && (!fallible || len(fn.parentPaths) != 0)) || (!propagated && fallible && !m.file.StrictOwnership) {
		return nil
	}
	return a.bindParentSlots(m, e, fn, a.bindingSymbols[b], env, fallible && !propagated)
}

func (a *analyzer) bindParentSlots(m *moduleScope, e *ast.Expression, fn, child *symbol, env resourceEnvironment, tagged bool) []*symbol {
	if child == nil {
		return nil
	}
	paths := fn.parentPaths
	if tagged && len(paths) == 0 {
		paths = []hir.ResultRelation{{Path: "result.ok", Parents: fn.parentSlots}}
	}
	args := a.callArguments(e)
	var parents []*symbol
	for _, slot := range fn.parentSlots {
		if slot >= len(args) {
			return nil
		}
		arg := args[slot]
		parent := a.sharedOwner(arg, env)
		if parent == nil {
			a.addUnsupported(m.file.Path, arg.Span, "dependent parent must be ref owner, an immutable local alias or a shared resource parameter")
			return nil
		}
		for _, r := range paths {
			if slices.Contains(r.Parents, slot) {
				child.resultOwners = append(child.resultOwners, resultOwner{strings.TrimPrefix(r.Path, "result"), parent})
			}
		}
		if !slices.Contains(parents, parent) {
			parents = append(parents, parent)
		}
	}
	if a.dependentCalls == nil {
		a.dependentCalls = map[*ast.Expression]bool{}
	}
	a.observeParentCall(e, fn, args, env)
	a.dependentCalls[e] = true
	return parents
}

func (a *analyzer) checkDependentWrite(e *ast.Expression, env resourceEnvironment) {
	if e == nil || len(a.dependentCalls) == 0 {
		return
	}
	root := borrowPlaceRoot(e)
	for root != nil && root.Kind == syntax.KindIndex && len(root.Children) > 0 {
		root = borrowPlaceRoot(root.Children[0])
	}
	owner := a.resolved[root]
	if owner == nil {
		return
	}
	a.protectParent(owner, e, env)
}

func (a *analyzer) protectParent(owner *symbol, e *ast.Expression, env resourceEnvironment) {
	// Candidates are function-wide, but scope and liveness belong to this branch.
	var first *symbol
	for _, child := range a.dependentChildren[owner] {
		s, tracked := env[child]
		if tracked && s.parents != nil && slices.Contains(*s.parents, owner) && s.state != ResourceDead && (first == nil || child.id < first.id) {
			first = child
		}
	}
	if first != nil {
		a.addDiagnosticRecord(Diagnostic{Code: "E1110", Primary: span(owner.source, e.Span), ResourceName: owner.name, DependentName: first.name,
			Related: []RelatedSpan{{Role: "owner", Span: span(owner.source, owner.declaration)}, {Role: "dependent", Span: env[first].declaration}}})
	}
}

// Flatten only immutable, single-origin loans. Never infer provenance from calls.
func (a *analyzer) sharedOwner(arg *ast.Expression, env resourceEnvironment) *symbol {
	for arg != nil && arg.Kind == syntax.KindGroup && len(arg.Children) == 1 {
		arg = arg.Children[0]
	}
	if arg == nil {
		return nil
	}
	if arg.Kind == syntax.KindPrefix && arg.Text == "&" && len(arg.Children) == 1 && arg.Children[0].Kind == syntax.KindPath {
		owner := a.resolved[arg.Children[0]]
		if env[owner].state == ResourceLive {
			return owner
		}
		return nil
	}
	p := a.resolved[arg]
	if arg.Kind != syntax.KindPath || p == nil || p.mutable {
		return nil
	}
	if p.aliasOwner != nil {
		return p.aliasOwner
	}
	if _, mut, ok := hir.BorrowElement(p.typ); ok && !mut && a.resourceCaller != nil && a.resourceCaller.function != nil {
		params := a.resourceCaller.function.Parameters
		for i := range params {
			if a.parameter[&params[i]] == p {
				return p
			}
		}
	}
	return nil
}

func (a *analyzer) trackSharedBinding(binding *ast.Binding, value *symbol, environment resourceEnvironment) {
	if value != nil && !binding.Mutable {
		if elem, mut, ok := hir.BorrowElement(value.typ); ok && !mut && a.resourceTypes[elem] != nil {
			value.aliasOwner = a.sharedOwner(binding.Expression, environment)
		}
	}
}
