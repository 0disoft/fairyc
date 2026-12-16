package cli

import (
	"strings"
	"testing"
)

func TestV275Factories(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "api.h", `void *start(int); void stop(void *); int prepare(void *, unsigned int, void **); int finish(void *);`)
	contract := `{"schema":"fairyc.handles/v2","resources":[{"type":"DB","factory":"open","acquire":"start","release":"stop","parameters":["i32"],"effects":[],"output":"owned","consume":"consume"},{"type":"Stmt","factory":"make_stmt","acquire":"prepare","release":"finish","parent":"DB","parameters":["u32"],"effects":[],"output":"out_owned","consume":"consume"}]}`
	writeV26(t, root, "handles.json", contract)
	cmd := "bind api.h --contracts handles.json"
	src := llvmCLI(t, root, cmd)
	if !strings.Contains(src, "prepare(owner.handle, arg0, edit raw") || !strings.Contains(src, "@depends_on(owner)") {
		t.Fatal(src)
	}
	writeV26(t, root, "src/main.fy", src+"\nmain() -> i32 { return 42 }\n")
	llvmCLI(t, root, "check")
	writeV26(t, root, "handles.json", strings.Replace(contract, "u32", "i32", 1))
	if code, _, _ := runForTest(strings.Fields(cmd), root); code == 0 {
		t.Fatal("accepted signedness drift")
	}
}
