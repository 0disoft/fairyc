package cli

import "testing"

func TestV236Tail(t *testing.T) {
	differentialV25(t, `
main() -> i32 {
    var a: [4]u8 = [1, 2, 3, 4]
    b: view []u8 = b"*"
    x := simd.read_u8x32(b, 0)
    simd.write_u8x32(edit a, 1, x)
    assert(a[0] == 1 && a[1] == 42 && a[2] == 0 && a[3] == 0)
    simd.write_u8x32(edit a, 4, x)
    simd.add_sat_bytes(edit a[1..3], 230)
    assert(a[0] == 1 && a[1] == 255 && a[2] == 230 && a[3] == 0)
    return 42
}
`, 42, "")
}
