package cli

import (
	"strings"
	"testing"
)

func TestV237Extent(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
@cpu(auto)
pick(i: usize, a: view []i32) -> i32 {
    return a[i]
}

main() -> i32 {
    a: [2]i32 = [1, 42]
    return pick(1, view a)
}
`)
	ir := llvmCLI(t, root, "emit --ir")
	for _, line := range []string{"%extent = extractvalue { ptr, i64 } %a1, 1", "icmp uge i64 %extent, 8", "icmp uge i64 %extent, 256"} {
		if !strings.Contains(ir, line) {
			t.Fatal(ir)
		}
	}
}
