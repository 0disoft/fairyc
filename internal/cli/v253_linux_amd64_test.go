package cli

import (
	"strings"
	"testing"
)

func TestV253Recursive(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
recur(x: view i32, n: i32) -> i32 {
    if n == 0 { return *x }
    return recur(x, n - 1)
}
main() -> i32 {
    a: i32 = 42
    return recur(view a, 3)
}
`)
	if s := llvmCLI(t, root, "emit --ir"); !strings.Contains(s, "readonly") {
		t.Fatal(s)
	}
}
