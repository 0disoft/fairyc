package semantic

import (
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// Raw addresses do not create safe loans. Remember direct local addresses
// and copies so a later dereference still respects live safe loans.
type rawOrigin struct {
	addressType hir.Type
	owner       *symbol
	literal     *ast.Expression
	null        bool
	knownOffset bool
	byteOffset  int64
	extent      int64
}

func (a *analyzer) rawInitializer(e *ast.Expression) rawOrigin {
	for e != nil {
		if origin, ok := a.pointerResults[e]; ok {
			return origin
		}
		switch e.Kind {
		case syntax.KindGroup, syntax.KindUnsafe:
			if len(e.Children) != 1 {
				return rawOrigin{}
			}
			e = e.Children[0]
		case syntax.KindBlock:
			if e.Block == nil {
				return rawOrigin{}
			}
			e = e.Block.Tail
		case syntax.KindLiteral:
			if a.expressionTypes[e] == hir.TypeUSize && isIntegerLiteral(e.Text) {
				cmp, ok := compareIntegerLiteralMagnitude(e.Text, 1)
				return rawOrigin{null: ok && cmp < 0}
			}
			return rawOrigin{null: e.Text == "null"}
		case syntax.KindPath:
			if s := a.resolved[e]; s != nil {
				return s.raw
			}
			return rawOrigin{}
		case syntax.KindCast:
			if len(e.Children) == 1 && isBorrowExpression(e.Children[0]) {
				owner := a.resolved[e.Children[0].Children[0]]
				if owner != nil {
					size := rawScalarBytes(owner.typ)
					return rawOrigin{owner: owner, knownOffset: size > 0, extent: size}
				}
			}
			if len(e.Children) == 1 && e.Children[0].Kind == syntax.KindLiteral && strings.HasPrefix(e.Children[0].Text, `b"`) {
				// Byte string literals carry hex-encoded cooked bytes.
				return rawOrigin{literal: e.Children[0], knownOffset: true, extent: int64(len(e.Children[0].Cooked) / 2)}
			}
			return rawOrigin{}
		default:
			return rawOrigin{}
		}
	}
	return rawOrigin{}
}

type rawAccess struct {
	owner *symbol
	write bool
}

func (f *borrowFlowAnalyzer) checkRawAccess(path *ast.Expression, environment borrowEnvironment) {
	access, ok := f.analyzer.rawAccesses[path]
	if !ok {
		return
	}
	kind := "shared"
	if access.write {
		kind = "mutable"
	}
	f.checkNamedBorrowCreation(path, access.owner, kind, environment)
}

func (c *typeChecker) checkRawDeref(expression *ast.Expression, result *hir.Expression, element hir.Type) hir.Type {
	path := assignmentRootPath(expression.Children[0])
	if !hir.CheckedArithmeticType(element) || path == nil {
		c.analyzer.addUnsupported(c.module.file.Path, expression.Span, "raw dereference requires a named pointer to u8, i32, u32, i64 or usize")
		return hir.TypeInvalid
	}
	if pointer := c.analyzer.resolved[path]; pointer != nil {
		if pointer.raw.owner != nil {
			if c.analyzer.rawAccesses == nil {
				c.analyzer.rawAccesses = make(map[*ast.Expression]rawAccess)
			}
			c.analyzer.rawAccesses[path] = rawAccess{owner: pointer.raw.owner}
		}
		if !indexedAssignmentTarget(expression) {
			c.checkRawPosition(pointer.raw, expression, element, false)
		}
		if pointer.raw.null {
			c.analyzer.addUnsupported(c.module.file.Path, expression.Span, "dereference of a known null pointer")
		}
	}
	c.requireRawScope(expression, result)
	return element
}

func (c *typeChecker) requireRawScope(expression *ast.Expression, result *hir.Expression) {
	if len(c.unsafeScopes) == 0 {
		c.analyzer.addDiagnostic("E5101", span(c.module.file.Path, expression.Span))
	} else {
		scope := c.unsafeScopes[len(c.unsafeScopes)-1]
		result.UnsafeScope = &scope
	}
}

// Only a full usize store can transfer address facts. Partial or compound
// writes invalidate the previous value, just as a direct reassignment does.
func (c *typeChecker) recordAddressStore(owner *symbol, width hir.Type, value *ast.Expression) {
	if owner == nil || owner.typ != hir.TypeUSize {
		return
	}
	var next rawOrigin
	if width == hir.TypeUSize && value != nil {
		next = c.analyzer.rawInitializer(value)
	}
	owner.raw = next
	c.rawWrites = append(c.rawWrites, owner)
}
