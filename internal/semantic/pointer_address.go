package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

func addressBuiltin(name string) bool {
	return name == "ptr_cast" || name == "ptr_to_addr" || name == "ptr_from_addr" || name == "ptr_with_addr"
}

func addressSelector(e *ast.Expression) bool {
	return e != nil && e.Kind == syntax.KindSpecialize && len(e.Children) == 1 && e.Children[0] != nil &&
		e.Children[0].Kind == syntax.KindPath && (hir.TypedMemoryBuiltin(e.Children[0].Text) || e.Children[0].Text == "ptr_from_addr" || e.Children[0].Text == "ptr_cast")
}

func (c *typeChecker) checkAddressBuiltin(e *ast.Expression, result *hir.Expression, name string, expected hir.Type) hir.Type {
	count := 2
	if name == "ptr_with_addr" {
		count++
	}
	if len(e.Children) != count || len(e.TypeArguments) != 0 {
		c.analyzer.addDiagnostic("E1010", result.Span)
		return hir.TypeInvalid
	}
	c.requireRawScope(e, result)
	result.Kind, result.Operator = hir.ExpressionPointerAddress, name
	var typ hir.Type
	var origin rawOrigin
	if name == "ptr_from_addr" || name == "ptr_cast" {
		element, mutable, explicit := hir.RawPointerElement(expected)
		if selector := e.Children[0]; addressSelector(selector) {
			if len(selector.TypeArguments) != 1 {
				c.analyzer.addDiagnostic("E1010", result.Span)
				return hir.TypeInvalid
			}
			element = c.canonicalType(selector.TypeArguments[0])
		}
		if name == "ptr_cast" {
			base, source := c.checkExpression(e.Children[1], hir.TypeInvalid)
			_, writable, _ := hir.RawPointerElement(source)
			if !explicit {
				mutable = writable
			}
			target := hir.RawPointer(element, mutable)
			if !hir.ValidRawPointerCast(source, target) {
				c.analyzer.addUnsupported(c.module.file.Path, e.Span, "ptr_cast requires integer or void pointers and cannot add write permission")
				return hir.TypeInvalid
			}
			origin = c.analyzer.rawInitializer(e.Children[1])
			// Only a known aligned local base proves a nonzero displacement misaligned.
			if width := rawScalarBytes(element); width > 1 && origin.knownOffset && origin.owner != nil &&
				rawScalarBytes(origin.owner.typ) >= width && origin.byteOffset%width != 0 {
				c.analyzer.addUnsupported(c.module.file.Path, e.Span, "ptr_cast target is misaligned")
			}
			result.Children = appendExpression(result.Children, base)
			return c.recordPointerResult(e, origin, target)
		}
		if !hir.CheckedArithmeticType(element) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, "ptr_from_addr requires an integer pointee type")
			return hir.TypeInvalid
		}
		typ = hir.RawPointer(element, mutable)
	} else {
		base, baseType := c.checkExpression(e.Children[1], hir.TypeInvalid)
		element, _, raw := hir.RawPointerElement(baseType)
		if !raw || !hir.CheckedArithmeticType(element) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, name+" requires a raw integer pointer")
			return hir.TypeInvalid
		}
		result.Children = appendExpression(result.Children, base)
		typ = baseType
		origin = c.analyzer.rawInitializer(e.Children[1])
	}
	if name == "ptr_to_addr" {
		origin.addressType = typ
		typ = hir.TypeUSize
	} else {
		source := e.Children[count-1]
		value, actual := c.checkExpression(source, hir.TypeUSize)
		result.Children = appendExpression(result.Children, value)
		c.requireType("E1006", value.Span, actual, hir.TypeUSize, result.Span)
		address := c.analyzer.rawInitializer(source)
		elem, mut, _ := hir.RawPointerElement(typ)
		from, write, known := hir.RawPointerElement(address.addressType)
		if known && (from != elem || mut && !write) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, "address conversion cannot retype or strengthen the source pointer")
		}
		if name == "ptr_from_addr" {
			origin = address
		} else {
			if origin.null || address.null || origin.disjoint(address) {
				c.analyzer.addUnsupported(c.module.file.Path, e.Span, "ptr_with_addr requires a non-null address in the base allocation")
			}
			// Preserve only the base's authority. A numeric address alone
			// proves neither a position within the object nor its lifetime.
			same := origin.owner != nil && origin.owner == address.owner || origin.literal != nil && origin.literal == address.literal
			origin.knownOffset = same && address.knownOffset
			origin.byteOffset = address.byteOffset
		}
		origin.addressType = hir.TypeInvalid
	}
	return c.recordPointerResult(e, origin, typ)
}

func (c *typeChecker) recordPointerResult(e *ast.Expression, origin rawOrigin, typ hir.Type) hir.Type {
	if c.analyzer.pointerResults == nil {
		c.analyzer.pointerResults = make(map[*ast.Expression]rawOrigin)
	}
	c.analyzer.pointerResults[e] = origin
	return typ
}
