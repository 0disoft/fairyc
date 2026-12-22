package hir

// Fixed-width intrinsics never cross a target-sized integer. A checked
// operation returns Result<T,u32> with a stable, non-guest error code.
const (
	FixedOverflow    = 1
	FixedZeroDivisor = 2
	FixedShiftRange  = 3
)

func FixedIntegerSignature(name string) ([]Type, Type, bool) {
	u := TypeU64
	switch name {
	case "bits::u64_from_words":
		return []Type{TypeU32, TypeU32}, u, true
	case "bits::u64_low", "bits::u64_high":
		return []Type{u}, TypeU32, true
	case "bits::u64_from_i64_bits":
		return []Type{TypeI64}, u, true
	case "bits::u64_to_i64_bits":
		return []Type{u}, TypeI64, true
	case "bits::u64_cmp":
		return []Type{u, u}, TypeI32, true
	case "bits::u64_not":
		return []Type{u}, u, true
	case "bits::u64_and", "bits::u64_or", "bits::u64_xor",
		"bits::u64_wrapping_add", "bits::u64_wrapping_sub", "bits::u64_wrapping_mul",
		"bits::u64_saturating_add", "bits::u64_saturating_sub", "bits::u64_saturating_mul":
		return []Type{u, u}, u, true
	case "bits::u64_checked_shl", "bits::u64_checked_shr":
		return []Type{u, TypeU32}, Result(u, TypeU32), true
	case "bits::u64_checked_add", "bits::u64_checked_sub", "bits::u64_checked_mul",
		"bits::u64_checked_div", "bits::u64_checked_rem":
		return []Type{u, u}, Result(u, TypeU32), true
	case "bits::u64_checked_u32":
		return []Type{u}, Result(TypeU32, TypeU32), true
	case "bits::u64_checked_i64":
		return []Type{u}, Result(TypeI64, TypeU32), true
	case "bits::i64_checked_div", "bits::i64_checked_rem":
		return []Type{TypeI64, TypeI64}, Result(TypeI64, TypeU32), true
	}
	return nil, TypeInvalid, false
}
