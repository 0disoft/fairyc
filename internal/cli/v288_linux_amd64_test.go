package cli

import (
	"fmt"
	"strings"
	"testing"
)

func TestV288ScanBoundaries(t *testing.T) {
	root, _ := llvmProject(t)
	var src strings.Builder
	src.WriteString("use std.search as scan\nmain() -> i32 {\n")
	for _, n := range []int{0, 1, 31, 32, 33, 127, 128, 129, 255, 256, 257} {
		data := strings.Repeat("a", n)
		fmt.Fprintf(&src, "    assert(scan.find(b%q, 0) == %d)\n", data, n)
		for _, i := range []int{0, 31, 32, 63, 64, 95, 96, 127, 128, n - 1} {
			if i < 0 || i >= n {
				continue
			}
			fmt.Fprintf(&src, "    assert(scan.find(b%q, 98) == %d)\n", data[:i]+strings.Repeat("b", n-i), i)
		}
	}
	src.WriteString("    return 42\n}\n")
	writeV26(t, root, "src/main.fy", src.String())
	for _, id := range targetsV25() {
		llvmCLI(t, root, "build --backend native --release --target "+string(id))
		runNativeV26(t, root, id, 42)
	}
}
