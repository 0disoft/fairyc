package cbackend

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

func (e *analysisBuilder) inspectAssembly(index int, op mir.Operation) error {
	if e.targetSpec.ID != target.X8664LinuxGNU {
		return CapabilityError{Function: e.functions[index].Name, Feature: "x86_64 Linux inline assembly"}
	}
	var types []hir.Type
	for _, v := range op.Operands {
		t, err := e.operandType(index, v)
		if err != nil {
			return err
		}
		types = append(types, t)
	}
	if !mir.ValidAssembly(op, types) {
		return fmt.Errorf("invalid inline assembly contract")
	}
	return nil
}

// Only the checked opcode and fixed positional operands reach the assembler.
// Source templates and Fairy identifiers never become C or assembler text.
func emitAssembly(out *strings.Builder, op mir.Operation) error {
	dst := fmt.Sprintf("fy_l_%d", op.DestinationLocal)
	var args []string
	for _, v := range op.Operands {
		s, err := cOperand(v)
		if err != nil {
			return err
		}
		args = append(args, s)
	}
	if op.Operator == "load" || op.Operator == "store" {
		fmt.Fprintf(out, "    if (!%s) __builtin_trap();\n", args[len(args)-1])
	}
	template := op.Operator
	output := ""
	switch op.Operator {
	case "pause", "nop", "mfence", "sfence", "lfence":
	case "load", "mov":
		output = `"=r"(` + dst + ")"
		template = "mov %1, %0"
		if op.Operator == "load" {
			template = "mov (%1), %0"
		}
	case "store":
		template = "mov %0, (%1)"
	case "bswap", "not", "neg", "add", "sub", "imul", "and", "or", "xor":
		last := len(args) - 1
		fmt.Fprintf(out, "    %s = %s;\n", dst, args[last])
		args = args[:last]
		output = `"+r"(` + dst + ")"
		if last == 0 {
			template += " %0"
		} else {
			template += " %1, %0"
		}
	default:
		return fmt.Errorf("unknown assembly opcode")
	}
	for i, s := range args {
		args[i] = `"r"(` + s + ")"
	}
	var clobbers []string
	for _, reg := range op.Fields {
		clobbers = append(clobbers, strconv.Quote(reg))
	}
	if op.Variant != "none" {
		clobbers = append(clobbers, `"memory"`)
	}
	// Clang can fold a bare volatile bswap template with constant inputs.
	// Keep the instruction opaque to intrinsic recognition.
	template += " # fairyc"
	fmt.Fprintf(out, "    __asm__ __volatile__(%q : %s : %s : %s);\n", template, output, strings.Join(args, ", "), strings.Join(clobbers, ", "))
	return nil
}
