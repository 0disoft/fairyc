package hir

// F32Cast conversions are explicit and distinct from lossless integer widening.
func F32Cast(from, to Type) bool {
	return from == TypeF32 && (to == TypeI32 || to == TypeU32) || to == TypeF32 && (from == TypeI32 || from == TypeU32)
}

func ScalarCast(from, to Type) bool {
	return ValuePreservingIntegerCast(from, to) || F32Cast(from, to)
}

func F32Binary(op string) bool {
	return op == "+" || op == "-" || op == "*" || op == "/"
}

// TruncateF32 validates before converting. No binary32 value lies strictly
// between -2147483649 and -2147483648. Negative fractions truncate to zero.
func TruncateF32(x float32, to Type) (int64, bool) {
	if to == TypeI32 && x >= -0x1p31 && x < 0x1p31 || to == TypeU32 && x > -1 && x < 0x1p32 {
		return int64(x), true
	}
	return 0, false
}
