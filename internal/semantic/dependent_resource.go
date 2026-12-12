package semantic

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// The source annotation is a promise by the factory. Its client must keep
// the named owner alive until the child's lexical cleanup has run.
func (c *typeChecker) dependentResult(fn *hir.Function, sym *symbol) {
	a := c.analyzer
	for _, attr := range c.function.Attributes {
		if attr.Name != "depends_on" {
			continue
		}
		result := fn.ResultType
		if success, failure, ok := hir.ResultElements(result); ok && !a.isResource(failure) {
			result = success
		}
		freeFunction := c.function.Owner == "" && len(c.function.TypeParameters) == 0 && !c.function.SourceGeneric
		if freeFunction && len(attr.Arguments) == 1 && sym.parentSlot == 0 && a.resourceTypes[result] != nil {
			for i, p := range fn.Parameters {
				elem, mutable, borrow := hir.BorrowElement(p.Type)
				if p.Name == attr.Arguments[0].Raw && !p.Mutable && borrow && !mutable && a.resourceTypes[elem] != nil {
					sym.parentSlot = i + 1
					fn.BorrowOrigin = fmt.Sprintf("DependsOn(%d)", i)
					break
				}
			}
			if sym.parentSlot != 0 {
				continue
			}
		}
		a.addUnsupported(c.module.file.Path, attr.Span, "@depends_on requires one shared resource parameter and a direct resource or Result resource return on a non-generic free function")
	}
}

func (a *analyzer) dependentBinding(m *moduleScope, b *ast.Binding, env resourceEnvironment) *symbol {
	e := b.Expression
	propagated := e != nil && e.Kind == syntax.KindPropagate && len(e.Children) == 1
	if propagated {
		e = e.Children[0]
	}
	if e == nil || e.Kind != syntax.KindCall || len(e.Children) == 0 {
		return nil
	}
	fn := a.resolved[e.Children[0]]
	if fn == nil || fn.parentSlot == 0 || fn.parentSlot >= len(e.Children) {
		return nil
	}
	_, _, fallible := hir.ResultElements(fn.typ)
	if b.Mutable || b.Name == "_" || propagated != fallible {
		return nil
	}
	arg := e.Children[fn.parentSlot]
	var parent *symbol
	if arg.Kind == syntax.KindPrefix && arg.Text == "&" && len(arg.Children) == 1 && arg.Children[0].Kind == syntax.KindPath {
		parent = a.resolved[arg.Children[0]]
		if env[parent].state != ResourceLive {
			return nil
		}
	} else if arg.Kind == syntax.KindPath && a.resourceCaller != nil && a.resourceCaller.function != nil {
		// A forwarded parameter outlives the callee. Local aliases can have
		// shorter loans and are deliberately excluded.
		caller := a.resourceCaller.function
		for i := range caller.Parameters {
			p := a.parameter[&caller.Parameters[i]]
			if p != nil && p == a.resolved[arg] {
				if _, mut, ok := hir.BorrowElement(p.typ); ok && !mut && !p.mutable {
					parent = p
				}
			}
		}
	}
	if parent == nil {
		a.addUnsupported(m.file.Path, arg.Span, "dependent parent must be ref owner or a shared resource parameter")
		return nil
	}
	if a.dependentCalls == nil {
		a.dependentCalls = map[*ast.Expression]bool{}
	}
	a.dependentCalls[e] = true
	return parent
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
	if len(a.dependentCalls) == 0 {
		return
	}
	var first *symbol
	for child, s := range env {
		if s.parent == owner && s.state != ResourceDead && (first == nil || child.id < first.id) {
			first = child
		}
	}
	if first != nil {
		a.addUnsupported(owner.source, e.Span, fmt.Sprintf("cannot move or modify %s while %s depends on it; end the child's scope first", owner.name, first.name))
	}
}
