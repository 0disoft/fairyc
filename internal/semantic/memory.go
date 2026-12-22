package semantic

import (
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// Width-specific register access uses the same verified operations as volatile access.
func registerAccess(name string) (string, hir.Type) {
	switch name {
	case "mmio::read_u8":
		return "volatile_read", hir.TypeU8
	case "mmio::read_u32":
		return "volatile_read", hir.TypeU32
	case "mmio::write_u8":
		return "volatile_write", hir.TypeU8
	case "mmio::write_u32":
		return "volatile_write", hir.TypeU32
	}
	return "", hir.TypeInvalid
}

func memoryBuiltin(name string, module *moduleScope) bool {
	if _, _, ok := hir.FixedIntegerSignature(name); ok && !module.file.Module.V2 {
		return false
	}
	if hir.HardwareOp(name) {
		return module.file.Module.V2
	}
	if op, _ := simdBuiltin(name, module); op != "" {
		return true
	}
	if op, _ := registerAccess(name); op != "" {
		return module.imports["mmio"] == nil && module.functions[name] == nil
	}
	if hir.TypedMemoryBuiltin(name) {
		return true
	}
	normalized := memoryName(name, module)
	params, _, safe := hir.MemorySignature(normalized)
	if !safe {
		return params != nil
	}
	if module.functions[name] != nil {
		return false
	}
	prefix, member, _ := strings.Cut(name, "::")
	imported := module.imports[prefix]
	return imported == nil || (imported.file.Module.Path == "std::bytes" && strings.HasPrefix(normalized, "bytes::") && imported.item(member) == nil)
}

func (c *typeChecker) checkMemory(e *ast.Expression, result *hir.Expression, name string) hir.Type {
	if strings.HasPrefix(name, "atomic::") && len(e.Children) > 1 {
		arg := e.Children[1]
		if arg.Kind == syntax.KindPrefix && len(arg.Children) == 1 {
			if sym := c.analyzer.resolved[arg.Children[0]]; sym != nil && sym.atomicLocal {
				return c.checkAtomicLocal(e, result, name, sym)
			}
		}
	}
	params, typ, safe := hir.MemorySignature(name)
	scalar := hir.TypeU32
	if strings.HasPrefix(name, "atomic::") && len(params) > 0 && len(e.Children) > 1 {
		if sym := c.analyzer.resolved[e.Children[1]]; sym != nil {
			if elem, _, raw := hir.RawPointerElement(sym.typ); raw && elem != hir.TypeU32 && (hir.AtomicInteger(elem) || hir.AtomicPointer(elem)) {
				scalar = elem
				params, typ, safe = hir.TypedAtomicSignature(name, scalar)
				result.TargetType = scalar
			}
		}
	}
	if params == nil {
		detail := "unsupported hardware operation " + name
		if strings.HasPrefix(name, "atomic::") {
			detail = "invalid atomic operation or memory order: " + name
		}
		c.analyzer.addUnsupported(c.module.file.Path, e.Span, detail)
		return hir.TypeInvalid
	}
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
			origins[i] = c.rawInitializer(arg)
		}
	}
	if strings.HasPrefix(name, "atomic::") && len(params) > 0 {
		origin := c.rawInitializer(e.Children[1])
		width := int64(8)
		if scalar == hir.TypeU32 {
			width = 4
		}
		if origin.null || origin.knownOffset && (origin.byteOffset%width != 0 || origin.extent-origin.byteOffset < width) {
			c.analyzer.addUnsupported(c.module.file.Path, e.Span, "atomic operation requires aligned "+scalar.String()+" storage")
		}
		c.recordMemoryAccess(e.Children[1], origin, !strings.HasPrefix(name, "atomic::load."))
	} else if name == "simd::scale_f32" || name == "simd::add_sat_even_u8" || name == "simd::add_sat_u8" {
		width, op := int64(4), "scale"
		if name == "simd::add_sat_even_u8" || name == "simd::add_sat_u8" {
			width, op = 1, "add_sat_u8"
		}
		origin := c.rawInitializer(e.Children[1])
		count := e.Children[2]
		if count.Kind == syntax.KindLiteral && isIntegerLiteral(count.Text) {
			if origin.null && count.Text != "0" {
				c.analyzer.addUnsupported(c.module.file.Path, e.Span, op+" requires live storage")
			}
			if origin.knownOffset {
				if cmp, ok := compareIntegerLiteralMagnitude(count.Text, uint64((origin.extent-origin.byteOffset)/width)); ok && cmp > 0 {
					c.analyzer.addUnsupported(c.module.file.Path, e.Span, op+" exceeds known storage")
				}
			}
		}
		c.recordMemoryAccess(e.Children[1], origin, true)
	} else if !safe && len(params) > 0 {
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
		write := i == 0 && name != "mem_compare"
		c.recordMemoryAccess(e.Children[i+1], o, write)
		if write {
			c.recordAddressStore(o.owner, hir.TypeInvalid, nil)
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

func memoryName(name string, m *moduleScope) string {
	prefix, member, ok := strings.Cut(name, "::")
	if ok && (member == "read_u32_le" || member == "read_u32_be") {
		if imported := m.imports[prefix]; imported != nil && imported.file.Module.Path == "std::bytes" {
			return "bytes::" + member
		}
	}
	return name
}

func (c *typeChecker) checkTypedMemory(e *ast.Expression, result *hir.Expression, name string) hir.Type {
	op, registerType := registerAccess(name)
	if op != "" {
		name = op
	}
	count := 2
	if name == "write_unaligned" || name == "volatile_write" {
		count++
	}
	if len(e.Children) != count || len(e.TypeArguments) != 0 {
		c.analyzer.addDiagnostic("E1010", result.Span)
		return hir.TypeInvalid
	}
	result.Kind, result.Operator = hir.ExpressionMemory, name
	var scalar hir.Type
	if op != "" {
		scalar = registerType
	} else if selector := e.Children[0]; addressSelector(selector) {
		if len(selector.TypeArguments) != 1 {
			c.analyzer.addDiagnostic("E1010", result.Span)
			return hir.TypeInvalid
		}
		scalar = c.canonicalType(selector.TypeArguments[0])
	} else if name == "byte_swap" {
		value, t := c.checkExpression(e.Children[1], hir.TypeInvalid)
		result.Children = appendExpression(result.Children, value)
		scalar = t
	}
	params, typ, safe := hir.TypedMemorySignature(name, scalar)
	if params == nil {
		c.analyzer.addUnsupported(c.module.file.Path, e.Span, name+" requires an integer scalar type")
		return hir.TypeInvalid
	}
	result.TargetType = scalar
	if !safe {
		c.requireRawScope(e, result)
	}
	var destination *symbol
	for i := len(result.Children); i < len(params); i++ {
		arg := e.Children[i+1]
		child, actual := c.checkExpression(arg, params[i])
		result.Children = appendExpression(result.Children, child)
		if i != 0 || name == "byte_swap" {
			c.requireType("E1006", child.Span, actual, params[i], result.Span)
			continue
		}
		if !hir.MemoryArgument(name, i, params[i], actual) {
			requirement := "a byte pointer with appropriate permissions"
			if name == "volatile_read" {
				requirement = "a pointer to the selected integer type"
			}
			if name == "volatile_write" {
				requirement = "a mutable pointer to the selected integer type"
			}
			c.analyzer.addUnsupported(c.module.file.Path, arg.Span, name+" requires "+requirement)
			return hir.TypeInvalid
		}
		write := name == "write_unaligned" || name == "volatile_write"
		owner, ok := c.checkFixedMemoryAccess(arg, c.rawScalarBytes(scalar), write)
		if !ok {
			c.analyzer.addUnsupported(c.module.file.Path, arg.Span, name+" access exceeds known storage")
			return hir.TypeInvalid
		}
		if write {
			destination = owner
		}
	}
	if destination != nil {
		c.recordAddressStore(destination, scalar, e.Children[2])
	}
	return typ
}

// Callers diagnose range failures at the source operation and update address
// facts only after the value being stored has been evaluated.
func (c *typeChecker) checkFixedMemoryAccess(arg *ast.Expression, width int64, write bool) (*symbol, bool) {
	origin := c.rawInitializer(arg)
	if origin.null || origin.knownOffset && origin.extent-origin.byteOffset < width {
		return nil, false
	}
	c.recordMemoryAccess(arg, origin, write)
	return origin.owner, true
}

func (c *typeChecker) recordMemoryAccess(arg *ast.Expression, o rawOrigin, write bool) {
	if o.owner == nil {
		return
	}
	if !hir.CheckedArithmeticType(o.owner.typ) && !hir.AtomicPointer(o.owner.typ) && o.owner.typ != hir.TypeU64 && !hir.IsFloatScalar(o.owner.typ) {
		c.analyzer.addUnsupported(c.module.file.Path, arg.Span, "memory operation requires integer storage")
		return
	}
	if c.analyzer.rawAccesses == nil {
		c.analyzer.rawAccesses = make(map[*ast.Expression]rawAccess)
	}
	c.analyzer.rawAccesses[arg] = rawAccess{owner: o.owner, write: write}
}

func (c *typeChecker) checkAtomicLocal(e *ast.Expression, result *hir.Expression, name string, sym *symbol) hir.Type {
	receiver := e.Children[1]
	want := "&mut"
	if strings.HasPrefix(name, "atomic::load.") {
		want = "&"
	}
	name = strings.Replace(name, "atomic::", "atomic_local::", 1)
	args, typ, _ := hir.TypedAtomicSignature(name, sym.typ)
	if args == nil || len(e.TypeArguments) != 0 || len(e.Children) != len(args)+1 || receiver.Text != want || receiver.Children[0].Kind != syntax.KindPath {
		c.analyzer.addUnsupported(c.module.file.Path, e.Span, "invalid atomic operation or memory order; use view for load and edit for updates")
		return hir.TypeInvalid
	}
	result.Kind, result.Operator, result.TargetType = hir.ExpressionMemory, name, sym.typ
	result.Children = []hir.Expression{{Kind: hir.ExpressionPath, Symbol: sym.id, Type: sym.typ, Span: span(c.module.file.Path, receiver.Children[0].Span), Value: sym.name}}
	for i := 1; i < len(args); i++ {
		child, t := c.checkExpression(e.Children[i+1], args[i])
		c.requireType("E1006", child.Span, t, args[i], result.Span)
		result.Children = appendExpression(result.Children, child)
	}
	return typ
}
