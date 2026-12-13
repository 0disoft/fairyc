package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
)

// Track the entry value only on the first write in a conditional path.
func (c *typeChecker) setRaw(s *symbol, next rawOrigin) {
	if c.rawScope != nil {
		if c.rawScope.before == nil {
			c.rawScope.before = make(map[*symbol]rawOrigin)
		}
		if _, seen := c.rawScope.before[s]; !seen {
			c.rawScope.before[s] = s.raw
		}
	}
	s.raw = next
}

type rawScope struct{ before map[*symbol]rawOrigin }

type rawAlternative struct {
	value rawOrigin
	arms  int
}

type rawJoin struct {
	writes map[*symbol]rawAlternative
	result rawAlternative
}

func (out *rawAlternative) add(origin rawOrigin) {
	if out.arms == 0 {
		out.value = origin
	} else if out.value != origin {
		out.value = rawOrigin{}
	}
	out.arms++
}

// Each arm starts from the same input. A path which does not write a
// symbol contributes its incoming value when the alternatives are joined.
func (c *typeChecker) checkRawArm(join *rawJoin, e *ast.Expression, expected hir.Type) (*hir.Expression, hir.Type) {
	parent := c.rawScope
	var scope rawScope
	c.rawScope = &scope
	result, typ := c.checkExpression(e, expected)
	if _, _, raw := hir.RawPointerElement(typ); raw || typ == hir.TypeUSize {
		join.result.add(c.analyzer.rawInitializer(e))
	}
	c.rawScope = parent
	for s, before := range scope.before {
		if join.writes == nil {
			join.writes = make(map[*symbol]rawAlternative)
		}
		out := join.writes[s]
		out.add(s.raw)
		join.writes[s] = out
		s.raw = before
	}
	return result, typ
}

func (c *typeChecker) joinRaw(join rawJoin, arms int, expr *ast.Expression) {
	if join.result.arms == arms && join.result.value != (rawOrigin{}) {
		if c.analyzer.pointerResults == nil {
			c.analyzer.pointerResults = make(map[*ast.Expression]rawOrigin)
		}
		c.analyzer.pointerResults[expr] = join.result.value
	}
	for s, out := range join.writes {
		if out.arms < arms && out.value != s.raw {
			out.value = rawOrigin{}
		}
		c.setRaw(s, out.value)
	}
}

// An iteration may be skipped or exit before its final assignment.
func (c *typeChecker) beginRawLoop() func() {
	parent := c.rawScope
	var scope rawScope
	c.rawScope = &scope
	return func() {
		c.rawScope = parent
		for s := range scope.before {
			c.setRaw(s, rawOrigin{})
		}
	}
}
