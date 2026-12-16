package cli

import (
	"strings"
	"testing"
)

func TestV259Floor(t *testing.T) {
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
	ir := llvmCLI(t, root, "emit --ir --dispatch-min 2048")
	for _, line := range []string{"%extent = extractvalue { ptr, i64 } %a1, 1", "icmp uge i64 %extent, 512"} {
		if !strings.Contains(ir, line) {
			t.Fatal(ir)
		}
	}
	buildV27(t, root, "--release --dispatch-min 2048")
	if r := buildV27(t, root, "--release --dispatch-min 4096"); r.FinalCache == "hit" || r.Links != 1 {
		t.Fatal(r)
	}
	if r := buildV27(t, root, "--release --dispatch-min 4096"); r.FinalCache != "hit" || r.Links != 0 {
		t.Fatal(r)
	}
}
