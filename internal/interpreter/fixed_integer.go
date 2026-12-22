package interpreter

import (
	"cmp"
	"math"

	"github.com/0disoft/fairyc/internal/chainprimitives"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func (r *executionState) executeFixedInteger(locals map[mir.LocalID]runtimeValue, op mir.Operation) error {
	if len(op.Operands) < 1 || len(op.Operands) > 2 {
		return capabilityError("invalid fixed integer operands")
	}
	var input [2]uint64
	for i, arg := range op.Operands {
		v, err := evaluate(locals, arg)
		if err != nil {
			return err
		}
		input[i] = v.scalar
	}
	a, b := input[0], input[1]
	var n uint64
	var code uint64
	var err error
	switch op.Operator {
	case "bits::u64_from_words":
		n = a | (b << 32)
	case "bits::u64_low":
		n = uint64(uint32(a))
	case "bits::u64_high":
		n = a >> 32
	case "bits::u64_from_i64_bits", "bits::u64_to_i64_bits":
		n = a
	case "bits::u64_cmp":
		locals[op.DestinationLocal] = i32Value(int32(cmp.Compare(a, b)))
		return nil
	case "bits::u64_and":
		n = a & b
	case "bits::u64_or":
		n = a | b
	case "bits::u64_xor":
		n = a ^ b
	case "bits::u64_not":
		n = ^a
	case "bits::u64_checked_shl", "bits::u64_checked_shr":
		if b >= 64 {
			code = hir.FixedShiftRange
		} else if op.Operator == "bits::u64_checked_shl" {
			n = a << b
		} else {
			n = a >> b
		}
	case "bits::u64_checked_u32":
		if a > math.MaxUint32 {
			code = hir.FixedOverflow
		}
		n = a
	case "bits::u64_checked_i64":
		if a > math.MaxInt64 {
			code = hir.FixedOverflow
		}
		n = a
	case "bits::u64_checked_add":
		n, err = chainprimitives.AddU64Checked(a, b)
	case "bits::u64_checked_sub":
		n, err = chainprimitives.SubU64Checked(a, b)
	case "bits::u64_checked_mul":
		n, err = chainprimitives.MulU64Checked(a, b)
	case "bits::u64_wrapping_add":
		n = chainprimitives.AddU64Wrapping(a, b)
	case "bits::u64_wrapping_sub":
		n = chainprimitives.SubU64Wrapping(a, b)
	case "bits::u64_wrapping_mul":
		n = chainprimitives.MulU64Wrapping(a, b)
	case "bits::u64_saturating_add":
		n = chainprimitives.AddU64Saturating(a, b)
	case "bits::u64_saturating_sub":
		n = chainprimitives.SubU64Saturating(a, b)
	case "bits::u64_saturating_mul":
		n = chainprimitives.MulU64Saturating(a, b)
	case "bits::u64_checked_div", "bits::u64_checked_rem":
		if b == 0 {
			code = hir.FixedZeroDivisor
		} else if op.Operator == "bits::u64_checked_div" {
			n = a / b
		} else {
			n = a % b
		}
	case "bits::i64_checked_div", "bits::i64_checked_rem":
		x, y := int64(a), int64(b)
		if y == 0 {
			code = hir.FixedZeroDivisor
		} else if x == math.MinInt64 && y == -1 {
			code = hir.FixedOverflow
		} else if op.Operator == "bits::i64_checked_div" {
			n = uint64(x / y)
		} else {
			n = uint64(x % y)
		}
	default:
		return capabilityError("unknown fixed integer operation")
	}
	if err != nil {
		code = hir.FixedOverflow
	}
	typ := op.Type
	success, _, checked := hir.ResultElements(typ)
	if checked {
		typ = success
	}
	v := runtimeValue{kind: valueStorageScalar, typ: hir.TypeU64, scalar: n}
	if typ == hir.TypeI64 {
		v = i64Value(int64(n))
	}
	if typ == hir.TypeU32 {
		v = unsignedRuntimeValue(typ, n)
	}
	if checked {
		variant := "ok"
		if code != 0 {
			variant = "err"
			v = unsignedRuntimeValue(hir.TypeU32, code)
		}
		v, err = r.resultValue(variant, v)
		if err != nil {
			return err
		}
	}
	locals[op.DestinationLocal] = v
	return nil
}
