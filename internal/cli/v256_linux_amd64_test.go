package cli

import (
	"strings"
	"testing"
)

func TestV256Pointer(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "api.h", "#ifdef __riscv\nint rv(int);\n#endif\nvoid *start(void); void stop(void *p);")
	if s := llvmCLI(t, root, "bind api.h --review --target riscv64-linux-gnu"); !strings.Contains(s, "rv(") {
		t.Fatal(s)
	}
	writeV26(t, root, "handles.json", `{"schema":"fairyc.handles/v1","resources":[{"type":"DB","factory":"open","acquire":"start","release":"stop","output":"owned","consume":"consume"}]}`)
	src := llvmCLI(t, root, "bind api.h --contracts handles.json")
	writeV26(t, root, "src/main.fy", src+"\nmain() -> i32 { return 42 }\n")
	llvmCLI(t, root, "check")
}
