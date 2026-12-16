package cli

import (
	"strings"
	"testing"
)

func TestV245Guard(t *testing.T) {
	root, _ := llvmProject(t)
	const s = `
sum(data: view []u8) -> usize {
    var i: usize = 0
    for i < data.len {
        if data[i] == 42 { return i }
        i += 1
    }
    return i
}
main() -> i32 { assert(sum(b"aa*") == 2)
 return 42 }
`
	writeV26(t, root, "src/main.fy", s)
	if out := llvmCLI(t, root, "inspect --bounds --function sum"); !strings.Contains(out, `"provenBoundsChecks":1`) {
		t.Fatal(out)
	}
	writeV26(t, root, "src/main.fy", strings.Replace(s, "data[i]", "data[i + 1]", 1))
	if out := llvmCLI(t, root, "inspect --bounds --function sum"); !strings.Contains(out, `"provenBoundsChecks":0`) {
		t.Fatal(out)
	}
}
