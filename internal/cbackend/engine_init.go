package cbackend

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/mir"
)

// The native bridge owns fresh, unaliased storage. For a straight-line
// constructor, materialize each zero-argument call once, in MIR order, then
// initialize the returned record directly. Keep the ordinary value-returning
// function available for other callers and fall back for any other shape.
func (a *emissionAnalysis) engineInitializer(index int) string {
	f := a.functions[index]
	record, ok := a.structByType[f.ResultType]
	if !ok || len(f.Parameters) != 0 || len(f.Resources) != 0 || len(f.RegionScopes) != 0 || f.Entry != 0 {
		return ""
	}
	var out strings.Builder
	fmt.Fprintf(&out, "static void fy_engine_init(%s *dst) {\n", a.structCTypeName(record))
	values := map[mir.LocalID]string{}
	arrays := map[mir.LocalID]mir.Operation{}
	value := func(v mir.Operand) string {
		if v.Kind == mir.OperandLocal {
			return values[v.Local]
		}
		s, err := cOperand(v)
		if err != nil {
			return ""
		}
		return s
	}
	for i, b := range f.Blocks {
		if int(b.ID) != i {
			return ""
		}
		term := b.Terminator
		for j, op := range b.Operations {
			id := op.DestinationLocal
			if id < 0 || values[id] != "" || arrays[id].Kind == mir.OperationArrayConstruct {
				return ""
			}
			switch op.Kind {
			case mir.OperationAssign, mir.OperationInitialize:
				if len(op.Operands) != 1 {
					return ""
				}
				values[id] = value(op.Operands[0])
				if values[id] == "" {
					return ""
				}
			case mir.OperationArrayConstruct:
				arrays[id] = op
			case mir.OperationStructConstruct:
				if i != len(f.Blocks)-1 || j != len(b.Operations)-1 || op.Type != f.ResultType ||
					term.Kind != mir.TerminatorReturn || term.ReturnValue.Kind != mir.OperandLocal || term.ReturnValue.Local != id {
					return ""
				}
				if !a.writeEngineFields(&out, record, op, arrays, value) {
					return ""
				}
				out.WriteString("}\n#define engine_init fy_engine_init\n")
				return out.String()
			default:
				return ""
			}
		}
		callee, ok := a.bySymbol[term.Callee]
		if !ok || term.Kind != mir.TerminatorCall || term.ForeignABI != "" || term.Parallel != nil || len(term.Arguments) != 0 ||
			len(term.Successors) != 1 || int(term.Successors[0]) != i+1 || term.DestinationLocal < 0 {
			return ""
		}
		id := term.DestinationLocal
		if values[id] != "" || arrays[id].Kind == mir.OperationArrayConstruct {
			return ""
		}
		typ, err := a.cValueType(a.functions[callee].ResultType)
		if err != nil || typ == "void" {
			return ""
		}
		values[id] = fmt.Sprintf("item_%d", id)
		fmt.Fprintf(&out, "    %s %s = %s();\n", typ, values[id], generatedFunctionName(callee))
	}
	return ""
}

func (a *emissionAnalysis) writeEngineFields(out *strings.Builder, record int, op mir.Operation, arrays map[mir.LocalID]mir.Operation, value func(mir.Operand) string) bool {
	fields := a.structTypes[record].definition.Fields
	if len(fields) != len(op.Operands) {
		return false
	}
	for k, v := range op.Operands {
		dst := "dst->" + a.structCFieldName(record, k)
		if a.rawArrayMember(op.Type, fields[k].Type) {
			return false
		}
		if array, found := arrays[v.Local]; v.Kind == mir.OperandLocal && found {
			if zeroIntegerArray(array.Operands) {
				fmt.Fprintf(out, "    memset(&%s, 0, sizeof %s);\n", dst, dst)
				continue
			}
			items := array.Operands
			if len(items) == 0 || value(items[0]) == "" || slices.ContainsFunc(items, func(item mir.Operand) bool { return item != items[0] }) {
				return false
			}
			fmt.Fprintf(out, "    for (uintptr_t i=0; i<%d; ++i) %s.data[i] = %s;\n", len(items), dst, value(items[0]))
		} else {
			if value(v) == "" {
				return false
			}
			fmt.Fprintf(out, "    %s = %s;\n", dst, value(v))
		}
	}
	return true
}
