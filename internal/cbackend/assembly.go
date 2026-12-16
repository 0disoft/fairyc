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
	if !(e.targetSpec.ID == target.AArch64LinuxGNU && op.Field == "aarch64" || e.targetSpec.ID == target.X8664LinuxGNU && op.Field == "x86_64" || e.targetSpec.ID == target.RISCV64LinuxGNU && op.Field == "riscv64") {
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
	form := hir.AssemblyFormOf(op.Operator)
	if form == hir.AssemblyLoad || form == hir.AssemblyStore {
		fmt.Fprintf(out, "    if (!%s) __builtin_trap();\n", args[len(args)-1])
	}
	template := op.Operator
	output := ""
	switch form {
	case hir.AssemblyNoOperands, hir.AssemblyFence:
	case hir.AssemblyLoad, hir.AssemblyMove:
		output = `"=r"(` + dst + ")"
		template = "mov %1, %0"
		if form == hir.AssemblyLoad {
			template = "mov (%1), %0"
		}
	case hir.AssemblyStore:
		template = "mov %0, (%1)"
	case hir.AssemblyUnary, hir.AssemblyBinary:
		last := len(args) - 1
		fmt.Fprintf(out, "    %s = %s;\n", dst, args[last])
		args = args[:last]
		output = `"+r"(` + dst + ")"
		if form == hir.AssemblyUnary {
			template += " %0"
		} else {
			if op.Field == "aarch64" {
				if op.Type == hir.TypeI32 || op.Type == hir.TypeU32 {
					template += " %w0, %w0, %w1"
				} else {
					template += " %0, %0, %1"
				}
			} else if op.Field == "riscv64" {
				if (op.Type == hir.TypeI32 || op.Type == hir.TypeU32) && (template == "add" || template == "sub" || template == "mul") {
					template += "w"
				}
				template += " %0, %0, %1"
			} else {
				template += " %1, %0"
			}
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
	if op.Field != "aarch64" {
		template += " # fairyc"
	}
	fmt.Fprintf(out, "    __asm__ __volatile__(%q : %s : %s : %s);\n", template, output, strings.Join(args, ", "), strings.Join(clobbers, ", "))
	return nil
}
