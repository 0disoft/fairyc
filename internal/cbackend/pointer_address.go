package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func (e *analysisBuilder) inspectPointerAddress(index int, op mir.Operation) error {
	if !mir.ValidPointerAddress(op) {
		return fmt.Errorf("invalid %s shape", op.Kind)
	}
	if op.Kind != mir.OperationPointerCast && e.targetSpec.Pointer.SizeBytes != 8 {
		return CapabilityError{Function: e.functions[index].Name, Feature: "64-bit pointer address conversion"}
	}
	return e.inspectRawOperands(index, op, hir.TypeUSize)
}

func (e *emitter) emitPointerAddress(out *strings.Builder, op mir.Operation) error {
	first, err := cOperand(op.Operands[0])
	if err != nil {
		return err
	}
	switch op.Kind {
	case mir.OperationPointerToAddress:
		fmt.Fprintf(out, "    fy_l_%d = (uintptr_t)%s;\n", op.DestinationLocal, first)
	case mir.OperationAddressToPointer, mir.OperationPointerCast:
		typ, err := e.analysis.cValueType(op.Type)
		if err != nil {
			return err
		}
		if op.Kind == mir.OperationPointerCast {
			fmt.Fprintf(out, "    fy_l_%d = (%s)%s;\n", op.DestinationLocal, typ, first)
			return nil
		}
		fmt.Fprintf(out, "    fy_l_%d = (%s)(uintptr_t)%s;\n", op.DestinationLocal, typ, first)
	case mir.OperationPointerWithAddress:
		addr, err := cOperand(op.Operands[1])
		if err != nil {
			return err
		}
		// Derive the result from the original typed pointer. Split the two
		// directions so the unsigned address difference cannot wrap.
		fmt.Fprintf(out, "    fy_l_%[1]d = (%[3]s >= (uintptr_t)%[2]s) ? %[2]s + ((%[3]s - (uintptr_t)%[2]s) / sizeof(*%[2]s)) : %[2]s - (((uintptr_t)%[2]s - %[3]s) / sizeof(*%[2]s));\n", op.DestinationLocal, first, addr)
	}
	return nil
}
