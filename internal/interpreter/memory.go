package interpreter

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func (r *executionState) executeMemory(locals map[mir.LocalID]runtimeValue, op mir.Operation) error {
	if _, _, safe := hir.MemorySignature(op.Operator); !safe {
		return capabilityErrorKind("raw-address", "%s requires a native backend", op.Operator)
	}
	dst, src, err := evaluateTwo(locals, op.Operands)
	if err != nil {
		return err
	}
	if !mir.ValidMemory(op, []hir.Type{dst.typ, src.typ}) || dst.kind != valueView || dst.view() == nil {
		return capabilityError("invalid byte slice operation")
	}
	n := dst.view().length
	copying := op.Operator == "mem::copy"
	if copying {
		if src.kind != valueView || src.view() == nil {
			return capabilityError("invalid copy source")
		}
		n = min(n, src.view().length)
	}
	for i := uint64(0); i < n; i++ {
		if err := r.consumeStep(); err != nil {
			return err
		}
		value := src
		if copying {
			value, err = r.indexedAt(src, i)
			if err != nil {
				return err
			}
		}
		if err := r.storeIndexed(dst, i, value); err != nil {
			return err
		}
	}
	if copying {
		locals[op.DestinationLocal] = runtimeValue{kind: valueUSize, scalar: n, typ: hir.TypeUSize}
	}
	return nil
}
