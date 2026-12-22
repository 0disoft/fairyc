package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// Use exact-width temporaries even when constants or the target pointer
// width would otherwise select narrower C arithmetic.
func (e *emitter) emitFixedInteger(out *strings.Builder, op mir.Operation, dst, a, b string) error {
	typ := "uint64_t"
	if strings.HasPrefix(op.Operator, "bits::i64_") {
		typ = "int64_t"
	}
	fmt.Fprintf(out, "    { %s x = (%s)(%s); ", typ, typ, a)
	if b != "" {
		fmt.Fprintf(out, "%s y = (%s)(%s); ", typ, typ, b)
	}
	expr, guard, sat := "", "", "UINT64_MAX"
	code := hir.FixedOverflow
	switch op.Operator {
	case "bits::u64_from_words":
		expr = "x | (y << 32)"
	case "bits::u64_low":
		expr = "(uint32_t)x"
	case "bits::u64_high":
		expr = "(uint32_t)(x >> 32)"
	case "bits::u64_from_i64_bits":
		expr = "x"
	case "bits::u64_to_i64_bits":
		expr = "fy_bits_to_i64(x)"
	case "bits::u64_cmp":
		expr = "(x > y) - (x < y)"
	case "bits::u64_and":
		expr = "x & y"
	case "bits::u64_or":
		expr = "x | y"
	case "bits::u64_xor":
		expr = "x ^ y"
	case "bits::u64_not":
		expr = "~x"
	case "bits::u64_checked_shl", "bits::u64_checked_shr":
		expr, guard, code = "x << (y & 63)", "y >= 64", hir.FixedShiftRange
		if op.Operator == "bits::u64_checked_shr" {
			expr = "x >> (y & 63)"
		}
	case "bits::u64_checked_u32":
		expr, guard = "(uint32_t)x", "x > UINT32_MAX"
	case "bits::u64_checked_i64":
		expr, guard = "(int64_t)x", "x > INT64_MAX"
	case "bits::u64_checked_add", "bits::u64_wrapping_add", "bits::u64_saturating_add":
		expr, guard = "x + y", "x > UINT64_MAX - y"
	case "bits::u64_checked_sub", "bits::u64_wrapping_sub", "bits::u64_saturating_sub":
		expr, guard, sat = "x - y", "x < y", "0"
	case "bits::u64_checked_mul", "bits::u64_wrapping_mul", "bits::u64_saturating_mul":
		expr, guard = "x * y", "y != 0 && x > UINT64_MAX / y"
	case "bits::u64_checked_div", "bits::u64_checked_rem", "bits::i64_checked_div", "bits::i64_checked_rem":
		expr, guard, code = "x / y", "y == 0", hir.FixedZeroDivisor
		if strings.HasSuffix(op.Operator, "_rem") {
			expr = "x % y"
		}
	default:
		return fmt.Errorf("unsupported fixed integer operation %s", op.Operator)
	}
	if _, _, checked := hir.ResultElements(op.Type); checked {
		tag, ok := e.analysis.taggedByType[op.Type]
		if !ok || guard == "" {
			return fmt.Errorf("missing checked integer result")
		}
		reject := func(condition string, reason int) {
			fmt.Fprintf(out, "if (%s) %s = (fy_tagged_%d){ .tag = FY_RESULT_ERR, .p_1 = %d }; else ", condition, dst, tag, reason)
		}
		reject(guard, code)
		if typ == "int64_t" {
			reject("x == INT64_MIN && y == -1", hir.FixedOverflow)
		}
		fmt.Fprintf(out, "%s = (fy_tagged_%d){ .tag = FY_RESULT_OK, .p_0 = %s }; }\n", dst, tag, expr)
	} else {
		if strings.HasPrefix(op.Operator, "bits::u64_saturating_") {
			expr = "(" + guard + ") ? " + sat + " : " + expr
		}
		fmt.Fprintf(out, "%s = %s; }\n", dst, expr)
	}
	return nil
}

// Only direct checked results and byte inputs are private to the scalar
// library. This does not admit arbitrary tagged locals or exported results.
func intrinsicLocals(fn mir.Function) (map[mir.LocalID]bool, map[mir.LocalID]bool) {
	results := make(map[mir.LocalID]bool)
	views := make(map[mir.LocalID]bool)
	for _, block := range fn.Blocks {
		for _, op := range block.Operations {
			if op.Kind != mir.OperationMemory {
				continue
			}
			_, _, fixed := hir.FixedIntegerSignature(op.Operator)
			_, read := hir.Endian(op.Operator)
			if read && len(op.Operands) == 2 && op.Operands[0].Kind == mir.OperandLocal {
				views[op.Operands[0].Local] = true
			}
			if !fixed && !read {
				continue
			}
			if _, _, checked := hir.ResultElements(op.Type); checked {
				results[op.DestinationLocal] = true
			}
		}
	}
	// MIR freezes the view before evaluating the offset. Include its source,
	// but do not admit unrelated slices or mutable storage.
	if len(views) > 0 {
		for _, block := range fn.Blocks {
			for _, op := range block.Operations {
				if op.Kind == mir.OperationAssign && views[op.DestinationLocal] && len(op.Operands) == 1 && op.Operands[0].Kind == mir.OperandLocal {
					views[op.Operands[0].Local] = true
				}
			}
		}
	}
	return results, views
}
