package semantic

import (
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
	"github.com/0disoft/fairyc/internal/target"
)

func pointerBuiltin(name string) bool {
	return name == "ptr_offset" || name == "ptr_byte_offset" || name == "ptr_distance"
}

func (c *typeChecker) checkPointerBuiltin(e *ast.Expression, result *hir.Expression, name string) hir.Type {
	if len(e.Children) != 3 || len(e.TypeArguments) != 0 {
		c.analyzer.addDiagnostic("E1010", result.Span)
		return hir.TypeInvalid
	}
	c.requireRawScope(e, result)
	base, typ := c.checkExpression(e.Children[1], hir.TypeInvalid)
	origin := c.rawInitializer(e.Children[1])
	element, mutable, raw := hir.RawPointerElement(typ)
	if !raw || !hir.CheckedArithmeticType(element) || origin.null {
		c.analyzer.addUnsupported(c.module.file.Path, e.Span, name+" requires a non-null integer pointer")
		return hir.TypeInvalid
	}
	result.Kind, result.Operator = hir.ExpressionPointerArithmetic, name
	expected := hir.TypeI64
	if name == "ptr_distance" {
		expected = typ
	}
	arg, argType := c.checkExpression(e.Children[2], expected)
	result.Children = appendExpression(result.Children, base, arg)
	if name == "ptr_distance" {
		c.requireType("E1006", arg.Span, argType, typ, base.Span)
		other := c.rawInitializer(e.Children[2])
		if other.null || origin.disjoint(other) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, "ptr_distance requires non-null pointers into the same allocation")
		}
		return hir.TypeI64
	}
	if argType != hir.TypeUSize && argType != hir.TypeI64 {
		c.requireType("E1006", arg.Span, argType, hir.TypeI64, base.Span)
	}
	if name == "ptr_byte_offset" {
		typ = hir.RawPointer(hir.TypeU8, mutable)
		element = hir.TypeU8
	}
	origin = c.shiftRawOrigin(origin, element, e.Children[2], e, true)
	if origin.owner != nil || origin.literal != nil {
		if c.analyzer.pointerResults == nil {
			c.analyzer.pointerResults = make(map[*ast.Expression]rawOrigin)
		}
		c.analyzer.pointerResults[e] = origin
	}
	return typ
}

// Different byte literals can share storage when their cooked bytes match.
func (o rawOrigin) disjoint(other rawOrigin) bool {
	if o.literal != nil && other.literal != nil {
		return o.literal.Cooked != other.literal.Cooked
	}
	if o.owner != nil && other.owner != nil {
		return o.owner != other.owner
	}
	return o.owner != nil && other.literal != nil || o.literal != nil && other.owner != nil
}

// p[i] is a single evaluation of *(ptr_offset(p, i)). The same typed
// address expression feeds a read, a store or a checked compound store.
func (c *typeChecker) checkRawIndex(e *ast.Expression, result, receiver *hir.Expression, element hir.Type) hir.Type {
	if c.checkRawDeref(e, result, element) == hir.TypeInvalid {
		return hir.TypeInvalid
	}
	origin := c.rawInitializer(e.Children[0])
	index, typ := c.checkExpression(e.Children[1], hir.TypeUSize)
	c.requireType("E1006", index.Span, typ, hir.TypeUSize, result.Span)
	c.shiftRawOrigin(origin, element, e.Children[1], e, false)
	address := hir.Expression{Kind: hir.ExpressionPointerArithmetic, Operator: "ptr_offset", Type: receiver.Type, Symbol: hir.NoSymbol, Span: result.Span, UnsafeScope: result.UnsafeScope}
	address.Children = appendExpression(nil, receiver, index)
	result.Kind, result.Operator = hir.ExpressionPrefix, "*"
	result.Children = []hir.Expression{address}
	return element
}

// Track the size of a directly addressed integer. Never infer
// a buffer length from the type of a foreign pointer.
func (c *typeChecker) rawScalarBytes(t hir.Type) int64 {
	switch t {
	case hir.TypeU8, hir.TypeI32, hir.TypeU32, hir.TypeF32, hir.TypeI64, hir.TypeUSize, hir.TypeU64:
		size, _ := target.LanguageLayout(target.ID(c.module.file.Module.TargetID), t.String())
		return int64(size.SizeBytes)
	}
	return 0
}

func (c *typeChecker) checkRawPosition(origin rawOrigin, e *ast.Expression, element hir.Type, allowEnd bool) {
	if !origin.knownOffset {
		return
	}
	size := origin.extent
	if origin.byteOffset < 0 || origin.byteOffset > size || !allowEnd && size-origin.byteOffset < c.rawScalarBytes(element) {
		c.analyzer.addUnsupported(c.module.file.Path, e.Span, "raw access outside the known allocation")
	}
}

func (c *typeChecker) shiftRawOrigin(origin rawOrigin, element hir.Type, delta, e *ast.Expression, allowEnd bool) rawOrigin {
	if !origin.knownOffset {
		return origin
	}
	negative := false
	for len(delta.Children) == 1 && (delta.Kind == syntax.KindGroup || delta.Kind == syntax.KindPrefix && (delta.Text == "-" || delta.Text == "+")) {
		if delta.Text == "-" {
			negative = !negative
		}
		delta = delta.Children[0]
	}
	if delta.Kind != syntax.KindLiteral || !isIntegerLiteral(delta.Text) {
		origin.knownOffset = false
		return origin
	}
	digits := strings.ReplaceAll(delta.Text, "_", "")
	base := 10
	if len(digits) > 2 && digits[0] == '0' && strings.ContainsRune("bBxX", rune(digits[1])) {
		base = 0
	}
	n, err := strconv.ParseUint(digits, base, 64)
	if err != nil || n > uint64(origin.extent) {
		c.analyzer.addUnsupported(c.module.file.Path, e.Span, "raw offset outside the known allocation")
		origin.knownOffset = false
		return origin
	}
	step := int64(n) * c.rawScalarBytes(element)
	if negative {
		step = -step
	}
	origin.byteOffset += step
	c.checkRawPosition(origin, e, element, allowEnd)
	return origin
}
