package semantic

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

func simdBuiltin(name string, m *moduleScope) (string, hir.Type) {
	if !strings.HasPrefix(name, "simd::") || m.imports["simd"] != nil || m.functions[name] != nil {
		return "", hir.TypeInvalid
	}
	if m.file.Module.V2 {
		switch name {
		case "simd::dot_u8", "simd::mask_select", "simd::compress", "simd::expand", "simd::min", "simd::max", "simd::mask_bits", "simd::add_sat", "simd::sub_sat", "simd::fma", "simd::mul", "simd::reduce_add":
			return name, hir.TypeInvalid
		}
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
	case "simd::masked_load", "simd::masked_store", "simd::tail_mask", "simd::gather":
		if !m.file.Module.V2 {
			return "", hir.TypeInvalid
		}
		fallthrough
	case "simd::load", "simd::load_unaligned", "simd::store", "simd::store_unaligned", "simd::splat":
		if t, ok := hir.SIMDType(name[i+1:], m.file.Module.V2); ok {
			return name[:i], t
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
			v = hir.DefaultSIMD(t)
		}
		if !hir.IsSIMD(v) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, name+" has no matching vector type")
			return hir.TypeInvalid
		}
	}
	if name == "simd::fma" {
		attrs := c.function.Attributes
		if len(attrs) != 1 || attrs[0].Name != "cpu" || len(attrs[0].Arguments) != 1 || attrs[0].Arguments[0].Raw != "fma" {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, "simd.fma requires @cpu(fma)")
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
		if name == "simd::gather" && i == 0 {
			origin := c.analyzer.rawInitializer(arg)
			count := e.Children[3]
			for count.Kind == syntax.KindGroup && len(count.Children) == 1 {
				count = count.Children[0]
			}
			if origin.null {
				c.analyzer.addUnsupported(c.module.file.Path, arg.Span, "gather requires a non-null base")
				return hir.TypeInvalid
			}
			if origin.knownOffset && count.Kind == syntax.KindLiteral && isIntegerLiteral(count.Text) {
				if cmp, ok := compareIntegerLiteralMagnitude(count.Text, uint64((origin.extent-origin.byteOffset)/4)); ok && cmp > 0 {
					c.analyzer.addUnsupported(c.module.file.Path, count.Span, "gather exceeds known storage")
					return hir.TypeInvalid
				}
			}
			c.recordMemoryAccess(arg, origin, false)
		} else if !safe && i == 0 {
			width := hir.SIMDBytes(v)
			if name == "simd::masked_load" || name == "simd::masked_store" {
				width = maskedAccessBytes(v, e.Children[len(e.Children)-1])
			}
			if _, ok := c.checkFixedMemoryAccess(arg, int64(width), typ == hir.TypeVoid); !ok {
				c.analyzer.addUnsupported(c.module.file.Path, arg.Span, fmt.Sprintf("SIMD access requires %d live bytes", width))
				return hir.TypeInvalid
			}
		}
	}
	return typ
}

// A sparse mask needs storage through its highest selected lane. Unknown
// masks conservatively require the full width when the extent is known.
func maskedAccessBytes(v hir.Type, mask *ast.Expression) int {
	for mask.Kind == syntax.KindGroup && len(mask.Children) == 1 {
		mask = mask.Children[0]
	}
	if mask.Kind == syntax.KindLiteral && isIntegerLiteral(mask.Text) {
		digits := strings.ReplaceAll(mask.Text, "_", "")
		base := 10
		if len(digits) > 2 && digits[0] == '0' && strings.ContainsRune("bBxX", rune(digits[1])) {
			base = 0
		}
		if value, err := strconv.ParseUint(digits, base, 64); err == nil {
			_, n := hir.SIMDShape(v)
			return bits.Len64(value&((uint64(1)<<n)-1)) * (hir.SIMDMaskBits(v) / 8)
		}
	}
	return hir.SIMDBytes(v)
}
