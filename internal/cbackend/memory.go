package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func (e *analysisBuilder) inspectMemory(index int, op mir.Operation) error {
	types := make([]hir.Type, len(op.Operands))
	for i, v := range op.Operands {
		t, err := e.operandType(index, v)
		if err != nil {
			return err
		}
		types[i] = t
	}
	if !mir.ValidMemory(op, types) {
		return fmt.Errorf("invalid memory intrinsic")
	}
	return nil
}

func emitMemory(out *strings.Builder, op mir.Operation) error {
	var args [3]string
	for i, v := range op.Operands {
		s, err := cOperand(v)
		if err != nil {
			return err
		}
		args[i] = s
	}
	a, b, n := args[0], args[1], args[2]
	dst := fmt.Sprintf("fy_l_%d", op.DestinationLocal)
	switch op.Operator {
	case "mem::copy":
		fmt.Fprintf(out, "    %s = (%s).length < (%s).length ? (%s).length : (%s).length;\n", dst, a, b, a, b)
		fmt.Fprintf(out, "    if (%s) memmove((%s).data, (%s).data, %s);\n", dst, a, b, dst)
		return nil
	case "mem::fill":
		fmt.Fprintf(out, "    if ((%s).length) memset((%s).data, %s, (%s).length);\n", a, a, b, a)
		return nil
	case "mem_zero":
		n, b = b, "0"
	case "mem_compare":
		fmt.Fprintf(out, "    %s = 0;\n", dst)
	}
	fmt.Fprintf(out, "    if (%s) {\n        if (!%s) abort();\n", n, a)
	if op.Operator == "mem_compare" || op.Operator == "mem_copy" || op.Operator == "mem_move" {
		fmt.Fprintf(out, "        if (!%s) abort();\n", b)
	}
	switch op.Operator {
	case "mem_copy":
		fmt.Fprintf(out, "        uintptr_t d = (uintptr_t)%s, s = (uintptr_t)%s, count = %s;\n        if ((d >= s ? d - s : s - d) < count) abort();\n        memcpy(%s, %s, %s);\n", a, b, n, a, b, n)
	case "mem_move":
		fmt.Fprintf(out, "        memmove(%s, %s, %s);\n", a, b, n)
	case "mem_set", "mem_zero":
		fmt.Fprintf(out, "        memset(%s, %s, %s);\n", a, b, n)
	case "mem_compare":
		fmt.Fprintf(out, "        int order = memcmp(%s, %s, %s);\n        %s = (order > 0) - (order < 0);\n", a, b, n, dst)
	default:
		return fmt.Errorf("unknown memory intrinsic")
	}
	out.WriteString("    }\n")
	return nil
}
