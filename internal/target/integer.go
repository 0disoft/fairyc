package target

// Unsigned describes checked arithmetic in the target's value domain.
type Unsigned struct {
	Bits uint64
	Max  uint64
}

func UnsignedWidth(bits uint64) Unsigned {
	return Unsigned{Bits: bits, Max: (uint64(1) << bits) - 1}
}

func USize(id ID) Unsigned {
	size, ok := LanguageLayout(id, "usize")
	if !ok {
		return Unsigned{}
	}
	return UnsignedWidth(uint64(size.SizeBytes) * 8)
}

func (u Unsigned) Multiply(a, b uint64) (uint64, bool) {
	if a > u.Max || b > u.Max || b != 0 && a > u.Max/b {
		return 0, false
	}
	return a * b, true
}
