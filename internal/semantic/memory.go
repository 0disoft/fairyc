package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

func memoryBuiltin(name string, module *moduleScope) bool {
	params, _, safe := hir.MemorySignature(name)
	return params != nil && (!safe || module.imports["mem"] == nil && module.functions[name] == nil)
}

func (c *typeChecker) checkMemory(e *ast.Expression, result *hir.Expression, name string) hir.Type {
	params, typ, safe := hir.MemorySignature(name)
	if len(e.Children) != len(params)+1 || len(e.TypeArguments) != 0 {
		c.analyzer.addDiagnostic("E1010", result.Span)
		return hir.TypeInvalid
	}
	result.Kind, result.Operator = hir.ExpressionMemory, name
	if !safe {
		c.requireRawScope(e, result)
	}
	var origins [2]rawOrigin
	for i, want := range params {
		arg := e.Children[i+1]
		child, actual := c.checkExpression(arg, want)
		result.Children = appendExpression(result.Children, child)
		if !hir.MemoryArgument(name, i, want, actual) {
			if want == hir.TypeInvalid {
				c.analyzer.addUnsupported(c.module.file.Path, arg.Span, name+" requires integer pointers and a writable destination")
			} else {
				c.requireType("E1006", child.Span, actual, want, result.Span)
			}
			return hir.TypeInvalid
		}
		if want == hir.TypeInvalid {
			origins[i] = c.analyzer.rawInitializer(arg)
		}
	}
	if !safe {
		c.checkMemoryRanges(e, name, origins)
	}
	return typ
}

func (c *typeChecker) checkMemoryRanges(e *ast.Expression, name string, origins [2]rawOrigin) {
	n := e.Children[len(e.Children)-1]
	for n.Kind == syntax.KindGroup && len(n.Children) == 1 {
		n = n.Children[0]
	}
	literal := n.Kind == syntax.KindLiteral && isIntegerLiteral(n.Text)
	if literal {
		if cmp, ok := compareIntegerLiteralMagnitude(n.Text, 1); ok && cmp < 0 {
			return
		}
	}
	exceeds := func(available int64) bool {
		if !literal {
			return false
		}
		cmp, ok := compareIntegerLiteralMagnitude(n.Text, uint64(available))
		return ok && cmp > 0
	}
	for i, o := range origins {
		if literal && o.null || o.knownOffset && exceeds(o.extent-o.byteOffset) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, "memory range exceeds known storage")
			return
		}
		if o.owner != nil {
			if !hir.CheckedArithmeticType(o.owner.typ) {
				c.analyzer.addUnsupported(c.module.file.Path, e.Span, "memory operation requires integer storage")
				return
			}
			if c.analyzer.rawAccesses == nil {
				c.analyzer.rawAccesses = make(map[*ast.Expression]rawAccess)
			}
			c.analyzer.rawAccesses[e.Children[i+1]] = rawAccess{owner: o.owner, write: i == 0 && name != "mem_compare"}
		}
	}
	a, b := origins[0], origins[1]
	if name == "mem_copy" && a.owner != nil && a.owner == b.owner && a.knownOffset && b.knownOffset {
		gap := a.byteOffset - b.byteOffset
		if gap < 0 {
			gap = -gap
		}
		if exceeds(gap) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, "mem_copy ranges overlap; use mem_move")
		}
	}
}
