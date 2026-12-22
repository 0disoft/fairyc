package cbackend

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

//go:embed batch/vector.inc
var vectorPrefix string

// A lane is one independent row. Only lower a straight-line, total f32
// expression ending in a literal success status. In particular no integer
// arithmetic, checked casts, calls or variable indexing can cross rows.
func batchVectors(fn mir.Function, input, output batchRecord) (string, bool) {
	if len(fn.Blocks) != 1 || len(fn.Parameters) != 1 || len(output.Fields) < 2 {
		return "", false
	}
	block := fn.Blocks[0]
	term := block.Terminator
	if term.Kind != mir.TerminatorReturn || term.ReturnValue.Kind != mir.OperandLocal {
		return "", false
	}
	values := map[mir.LocalID]string{}
	value := func(x mir.Operand) string {
		switch x.Kind {
		case mir.OperandLocal:
			return values[x.Local]
		case mir.OperandStorageScalar:
			if x.Type == hir.TypeF32 {
				if s, err := cOperand(x); err == nil {
					return "fy_splat(" + s + ")"
				}
			}
		}
		return ""
	}
	var b strings.Builder
	b.WriteString(vectorPrefix)
	b.WriteString("static inline void fy_four(const unsigned char *src, unsigned char *dst, uint32_t i, uint32_t n) {\n")
	for j, op := range block.Operations {
		args := op.Operands
		var expr string
		switch op.Kind {
		case mir.OperationFieldRead:
			if len(args) != 1 || args[0].Kind != mir.OperandLocal || args[0].Local != fn.Parameters[0] || op.Type != hir.TypeF32 {
				return "", false
			}
			for _, f := range input.Fields {
				if f.Name == op.Field && f.Step == 4 && f.Element == "f32" {
					expr = fmt.Sprintf("fy_load4(src + %d*n + 4*i)", f.OffsetBytes)
					break
				}
			}
		case mir.OperationInitialize, mir.OperationAssign:
			if len(args) != 1 {
				return "", false
			}
			expr = value(args[0])
		case mir.OperationBinary:
			if op.Type != hir.TypeF32 || op.OwnerType != hir.TypeF32 || len(args) != 2 {
				return "", false
			}
			name := map[string]string{"+": "add", "-": "sub", "*": "mul", "/": "div"}[op.Operator]
			a, c := value(args[0]), value(args[1])
			if name == "" || a == "" || c == "" {
				return "", false
			}
			expr = fmt.Sprintf("fy_%s(%s, %s)", name, a, c)
		case mir.OperationStructConstruct:
			if j != len(block.Operations)-1 || op.DestinationLocal != term.ReturnValue.Local || op.Type != fn.ResultType || len(args) != len(output.Fields) || args[0].Kind != mir.OperandU32 || args[0].U64 != 0 {
				return "", false
			}
			b.WriteString("    memset(dst + 4*i, 0, 16);\n")
			for k, f := range output.Fields[1:] {
				v := value(args[k+1])
				if f.Element != "f32" || f.Step != 4 || v == "" {
					return "", false
				}
				fmt.Fprintf(&b, "    fy_store4(dst + %d*n + 4*i, %s);\n", f.OffsetBytes, v)
			}
			b.WriteString("}\n")
			return b.String(), true
		default:
			return "", false
		}
		if expr == "" || op.DestinationLocal == fn.Parameters[0] {
			return "", false
		}
		local := fmt.Sprintf("v%d", j)
		values[op.DestinationLocal] = local
		fmt.Fprintf(&b, "    fy_vec %s = %s; (void)%s;\n", local, expr, local)
	}
	return "", false
}
