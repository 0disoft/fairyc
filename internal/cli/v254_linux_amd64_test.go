package cli

import "testing"

func TestV254Bits(t *testing.T) {
	differentialV25(t, `
main() -> i32 {
    assert(bits.trailing_zeros(0) == 64 && bits.leading_zeros(0) == 64)
    assert(bits.trailing_zeros(8) == 3 && bits.leading_zeros(8) == 60)
    assert(bits.count_ones(18446744073709551615) == 64)
    return 42
}
`, 42, "")
}
