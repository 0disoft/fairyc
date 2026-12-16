package cli

import (
	"strings"
	"testing"
)

const vectorLoop = `flip(a: *i32, n: usize) {
    var i: usize = 0
    unsafe {
        for i < n {
            a[i] = a[i] ^ 255
            i += 1
        }
    }
}

@ffi_unchecked
extern C data() -> *i32

main() -> i32 {
    unsafe {
        p := data()
        flip(p, 4097)
        assert(p[4096] == 255)
        return p[0]
    }
}
`

func TestV226Induction(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", vectorLoop)
	if ir := llvmCLI(t, root, "emit --ir"); strings.Contains(ir, "llvm.uadd.with.overflow") {
		t.Fatal(ir)
	}
	if info := llvmCLI(t, root, "inspect --release --function flip --vectorization"); !strings.Contains(info, "loop-vectorize:Vectorized") {
		t.Fatal(info)
	}
	for _, change := range []string{"i += 2", "i = n\n            i += 1"} {
		writeV26(t, root, "src/main.fy", strings.Replace(vectorLoop, "i += 1", change, 1))
		if ir := llvmCLI(t, root, "emit --ir"); !strings.Contains(ir, "llvm.uadd.with.overflow") {
			t.Fatal(ir)
		}
	}
}
