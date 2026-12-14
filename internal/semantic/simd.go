package semantic

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
)

func simdBuiltin(name string, m *moduleScope) (string, hir.Type) {
	if !strings.HasPrefix(name, "simd::") || m.imports["simd"] != nil || m.functions[name] != nil {
		return "", hir.TypeInvalid
	}
	if m.file.Module.V2 && (name == "simd::mul" || name == "simd::reduce_add") {
		return name, hir.TypeInvalid
	}
	switch name {
	case "simd::add", "simd::sub", "simd::and", "simd::or", "simd::xor", "simd::equal", "simd::greater", "simd::select", "simd::shuffle", "simd::extract", "simd::splat":
		return name, hir.TypeInvalid
	}
	i := strings.LastIndexByte(name, '_')
	if i < 0 {
		return "", hir.TypeInvalid
	}
	switch name[:i] {
	case "simd::load", "simd::load_unaligned", "simd::store", "simd::store_unaligned", "simd::splat":
		switch name[i+1:] {
		case "u8x32", "i32x8", "u32x8", "f32x4", "f32x8", "f64x2", "f64x4":
			if m.file.Module.V2 {
				return name[:i], hir.ParseType(name[i+1:])
			}
		case "u8x16":
			return name[:i], hir.TypeU8x16
		case "i32x4":
			return name[:i], hir.TypeI32x4
		case "u32x4":
			return name[:i], hir.TypeU32x4
		}
	}
	return "", hir.TypeInvalid
}

func (c *typeChecker) checkSIMD(e *ast.Expression, result *hir.Expression, name string, v hir.Type) hir.Type {
	if len(e.Children) < 2 || len(e.TypeArguments) != 0 {
		c.analyzer.addDiagnostic("E1010", result.Span)
		return hir.TypeInvalid
	}
	if v == hir.TypeInvalid {
		first, t := c.checkExpression(e.Children[1], hir.TypeInvalid)
		result.Children = appendExpression(result.Children, first)
		v = t
		if name == "simd::splat" {
			switch t {
			case hir.TypeU8:
				v = hir.TypeU8x16
			case hir.TypeI32:
				v = hir.TypeI32x4
			case hir.TypeU32:
				v = hir.TypeU32x4
			default:
				v = hir.TypeInvalid
			}
		}
		if !hir.IsSIMD(v) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, name+" has no matching vector type")
			return hir.TypeInvalid
		}
	}
	params, typ, safe := hir.TypedMemorySignature(name, v)
	if params == nil || len(e.Children) != len(params)+1 {
		c.analyzer.addDiagnostic("E1010", result.Span)
		return hir.TypeInvalid
	}
	result.Kind, result.Operator, result.TargetType = hir.ExpressionMemory, name, v
	if !safe {
		c.requireRawScope(e, result)
	}
	for i := len(result.Children); i < len(params); i++ {
		arg := e.Children[i+1]
		child, t := c.checkExpression(arg, params[i])
		result.Children = appendExpression(result.Children, child)
		if !hir.MemoryArgument(name, i, params[i], t) {
			c.requireType("E1006", child.Span, t, params[i], result.Span)
			return hir.TypeInvalid
		}
		if !safe && i == 0 {
			if _, ok := c.checkFixedMemoryAccess(arg, int64(hir.SIMDBytes(v)), typ == hir.TypeVoid); !ok {
				c.analyzer.addUnsupported(c.module.file.Path, arg.Span, fmt.Sprintf("SIMD access requires %d live bytes", hir.SIMDBytes(v)))
				return hir.TypeInvalid
			}
		}
	}
	return typ
}
