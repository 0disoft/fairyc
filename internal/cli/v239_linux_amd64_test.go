package cli

import "testing"

func TestV239Kernels(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
use std.search as search
use std.numeric as numeric
use std.simd as lanes

main() -> i32 {
    b: view []u8 = b"0123456789012345678901234567890xy"
    assert(search.find(b, 120) == 31)
    assert(search.find(b, 121) == 32)
    assert(search.find(b, 0) == b.len)
    assert(search.find(b"", 0) == 0)
    assert(lanes.chunk_len(1) == 1)
    var a: [2]u8 = [1, 253]
    lanes.brighten(edit a, 3)
    assert(a[0] == 4 && a[1] == 255)
    v: [2]i32 = [11, 31]
    return numeric.sum_i32(view v)
}
`)
	llvmCLI(t, root, "lock --native --release")
	llvmCLI(t, root, "check --locked")
	for _, k := range []string{"c", "native"} {
		llvmCLI(t, root, "build --locked --release --backend "+k)
		runNativeV26(t, root, targetsV25()[0], 42)
	}
}
