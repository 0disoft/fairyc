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

func TestV257Retry(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "api.h", "int start(void **); int stop(void *);")
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["api.c"]}`)
	writeV26(t, root, "api.c", `#include <stdlib.h>
static int x, count;
int start(void **p) { *p=&x; return 0; }
int stop(void *p) { if (p!=&x||++count>2) abort(); return count==1?5:0; }
`)
	writeV26(t, root, "handles.json", `{"schema":"fairyc.handles/v1","resources":[{"type":"DB","factory":"open","acquire":"start","release":"stop","output":"out_owned","consume":"consume_success","close":"finish"}]}`)
	src := llvmCLI(t, root, "bind api.h --contracts handles.json")
	writeV26(t, root, "src/main.fy", src+`
@effects(filesystem)
main() -> i32 {
    var db: DB = switch (open()) {
        case .ok(item) : { move item }
        case .err(_) : { return 1 }
    }
    if finish(edit db).is_ok { return 2 }
    ok := finish(edit db) catch err { return 3 }
    if !ok { return 4 }
    again := finish(edit db) catch err { return 5 }
    if again { return 6 }
    return 42
}
`)
	for _, kind := range []string{"c", "native"} {
		llvmCLI(t, root, "build --backend "+kind+" --release")
		runNativeV26(t, root, targetsV25()[0], 42)
	}
}
