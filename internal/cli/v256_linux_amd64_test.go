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

func TestV257Close(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "api.h", "int start(void **p); int stop(void *p);")
	for _, mode := range []string{"consume", "consume_success"} {
		writeV26(t, root, "handles.json", `{"schema":"fairyc.handles/v1","resources":[{"type":"DB","factory":"open","acquire":"start","release":"stop","output":"out_owned","consume":"`+mode+`","close":"finish"}]}`)
		src := llvmCLI(t, root, "bind api.h --contracts handles.json")
		if (strings.LastIndex(src, "status != 0") < strings.Index(src, "value.handle = empty")) != (mode == "consume_success") {
			t.Fatal(src)
		}
		writeV26(t, root, "src/main.fy", src+"\nmain() -> i32 { return 42 }\n")
		llvmCLI(t, root, "check")
	}
}
