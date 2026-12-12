package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/mir"
)

func (e *analysisBuilder) inspectPointerArithmetic(functionIndex int, op mir.Operation) error {
	if !mir.ValidPointerArithmetic(op) {
		return fmt.Errorf("invalid %s shape", op.Kind)
	}
	return e.inspectRawOperands(functionIndex, op, op.IndexType)
}

func (e *emitter) emitPointerArithmetic(out *strings.Builder, op mir.Operation) error {
	base, err := cOperand(op.Operands[0])
	if err != nil {
		return err
	}
	delta, err := cOperand(op.Operands[1])
	if err != nil {
		return err
	}
	if op.Kind == mir.OperationPointerDistance {
		fmt.Fprintf(out, "    fy_l_%d = (int64_t)(%s - %s);\n", op.DestinationLocal, base, delta)
		return nil
	}
	if op.Kind == mir.OperationPointerByteOffset {
		typ, err := e.analysis.cValueType(op.Type)
		if err != nil {
			return err
		}
		base = "(" + typ + ")" + base
	}
	fmt.Fprintf(out, "    fy_l_%d = %s + (%s);\n", op.DestinationLocal, base, delta)
	return nil
}
