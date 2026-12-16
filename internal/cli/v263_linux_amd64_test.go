package cli

import (
	"strings"
	"testing"
)

func TestV263Scopes(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
copy(a: edit []i32, b: view []i32) {
    var i: usize = 0
    for i < a.len && i < b.len {
        a[i] = b[i]
        i += 1
    }
}
main() -> i32 {
    var a: [128]i32 = [0 repeat 128]
    b: [128]i32 = [42 repeat 128]
    copy(edit a, view b)
    return a[127]
}
`)
	ir := llvmCLI(t, root, "emit --ir")
	if !strings.Contains(ir, "!noalias") || !strings.Contains(ir, "!alias.scope") {
		t.Fatal(ir)
	}
	llvmCLI(t, root, "build --backend native --release")
	runNativeV26(t, root, targetsV25()[0], 42)
}
