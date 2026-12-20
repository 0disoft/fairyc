package semantic

import (
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

func (c *typeChecker) checkAssembly(e *ast.Expression, r *hir.Expression, expected hir.Type) hir.Type {
	if c.function != nil && c.function.Unsafe && len(c.unsafeScopes) == 1 {
		c.analyzer.addDiagnostic("E5101", r.Span)
	} else {
		c.requireRawScope(e, r)
	}
	asm := e.Assembly
	reject := func(reason string) hir.Type {
		c.analyzer.addUnsupported(c.module.file.Path, e.Span, "asm: "+reason)
		return hir.TypeInvalid
	}
	if asm == nil || len(asm.Outputs) > 1 || len(asm.Memory) > 1 || len(e.Children) > 2 {
		return reject("expected at most one output, two inputs and one memory declaration")
	}
	result := hir.TypeVoid
	out := ""
	if len(asm.Outputs) == 1 {
		result = expected
		out = asm.Outputs[0]
	}
	memory := "none"
	if len(asm.Memory) == 1 {
		memory = asm.Memory[0]
	}
	names := []string{}
	for _, arg := range e.Children {
		if arg == nil || arg.Kind != syntax.KindPath {
			return reject("expected a named register operand")
		}
		if len(names) > 0 && names[0] == arg.Text || !asm.InOut && arg.Text == out {
			return reject("declare each operand once")
		}
		names = append(names, arg.Text)
	}
	// Inout is always the last MIR input regardless of declaration order.
	if asm.InOut && len(names) == 2 && names[0] == out {
		names[0], names[1] = names[1], names[0]
	}
	opcode, operands, _ := strings.Cut(strings.TrimSpace(asm.Instruction), " ")
	operands = strings.ReplaceAll(operands, " ", "")
	placeholder := func(name string) string { return "{" + name + "}" }
	three := asm.Target == "riscv64" || asm.Target == "aarch64"
	if three {
		if !c.module.file.Module.V2 {
			return reject(asm.Target + " requires language 22")
		}
		if asm.InOut && len(names) == 2 {
			if operands != placeholder(out)+","+placeholder(out)+","+placeholder(names[0]) {
				return reject("expected {dst}, {dst}, {src}")
			}
			operands = placeholder(names[0]) + "," + placeholder(out)
		}
	}
	form := hir.AssemblyFormOf(opcode)
	switch {
	case three && form == hir.AssemblyBinary && !asm.InOut && out != "" && len(names) == 2 && operands == placeholder(out)+","+placeholder(names[0])+","+placeholder(names[1]):
		// The canonical binary form receives the right input first.
		names[0], names[1] = names[1], names[0]
	case form == hir.AssemblyMove && !asm.InOut && out != "" && len(names) == 1:
		if operands == "("+placeholder(names[0])+"),"+placeholder(out) {
			opcode = "load"
		} else if operands != placeholder(names[0])+","+placeholder(out) {
			return reject("expected mov {src}, {dst} or mov ({ptr}), {dst}")
		}
	case form == hir.AssemblyMove && out == "" && len(names) == 2 && operands == placeholder(names[0])+",("+placeholder(names[1])+")":
		opcode = "store"
	case asm.InOut && len(names) == 1 && operands == placeholder(out) && form == hir.AssemblyUnary:
	case asm.InOut && len(names) == 2 && operands == placeholder(names[0])+","+placeholder(out) && form == hir.AssemblyBinary:
	case out == "" && len(names) == 0 && operands == "":
	default:
		return reject("unsupported instruction or operand binding")
	}
	var types []hir.Type
	for i, name := range names {
		arg := e.Children[i]
		if arg.Text != name {
			arg = e.Children[1-i]
		}
		child, t := c.checkExpression(arg, hir.TypeInvalid)
		types = append(types, t)
		r.Children = appendExpression(r.Children, child)
		if (opcode == "load" || opcode == "store") && i == len(names)-1 {
			elem, _, _ := hir.RawPointerElement(t)
			owner, ok := c.checkFixedMemoryAccess(arg, c.rawScalarBytes(elem), opcode == "store")
			if !ok {
				return reject("invalid memory range")
			}
			if opcode == "store" {
				c.recordAddressStore(owner, elem, e.Children[0])
			}
		}
	}
	if !hir.ValidAssembly(asm.Target, opcode, memory, asm.Clobbers, result, types) {
		return reject("unsupported target, register type, clobber or memory effect")
	}
	r.Kind, r.Operator, r.Value, r.Variant, r.Fields = hir.ExpressionAssembly, opcode, asm.Target, memory, asm.Clobbers
	return result
}
