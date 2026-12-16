package cli

import (
	"strings"
	"testing"
)

func TestV246Typed(t *testing.T) {
	differentialV25(t, `
main() -> i32 {
    a: [3]i32 = [1, -7, 42]
    var b: [4]i32 = [5, 6, 7, 8]
    x := simd.read_i32x4(view a, 1)
    simd.write_i32x4(edit b, 1, x)
    assert(b[0] == 5 && b[1] == -7 && b[2] == 42 && b[3] == 0)
    c: [2]u32 = [1, 42]
    var d: [2]u32 = [4, 5]
    y := simd.read_u32x8(view c, 1)
    simd.write_u32x8(edit d, 0, y)
    assert(d[0] == 42 && d[1] == 0)
    return b[2]
}
`, 42, "")
}
func TestV246Auto(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
flip(a: edit []i32) {
    var i: usize = 0
    for i < a.len {
        a[i] = a[i] ^ 255
        i += 1
    }
}

main() -> i32 {
    var a: [128]i32 = [213 repeat 128]
    flip(edit a)
    return a[127]
}
`)
	if s := llvmCLI(t, root, "inspect --function flip --release --optimization-report --json"); !strings.Contains(s, `"provenBoundsChecks":2`) || !strings.Contains(s, `"optimizedBoundsTrapSites":0`) || !strings.Contains(s, `"name":"Vectorized"`) {
		t.Fatal(s)
	}
}
