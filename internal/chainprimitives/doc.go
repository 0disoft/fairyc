// Package chainprimitives owns a host-independent fixed-width unsigned
// arithmetic oracle for possible future contract targets. It is
// compiler-internal and does not make u64, u128, or u256 available in Fairy C
// source by itself.
//
// The package deliberately separates three concerns:
//
//   - checked arithmetic remains the ordinary default;
//   - wrapping and saturating behavior require explicit names;
//   - parsing and byte conversion use exact target-independent widths.
//
// The name-first fixed integer intrinsics reuse the u64 arithmetic here.
// This does not expose the wider integer types or impose guest fuel costs.
package chainprimitives
