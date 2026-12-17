package cli

import "testing"

func TestBindCStringIndexCollision(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "api.h", "void *create(const char *, int); void destroy(void *);")
	for _, params := range []string{
		`[{"name":"i","type":"cstring","ownership":"borrow"},{"name":"i1","type":"i32"}]`,
		`[{"name":"name","type":"cstring","ownership":"borrow"},{"name":"i","type":"i32"}]`,
	} {
		writeV26(t, root, "handles.json", `{"schema":"fairyc.handles/v3","resources":[{"type":"Session","factory":"open","acquire":"create","release":"destroy","output":"owned","consume":"consume","effects":[],"parameters":`+params+`}]}`)
		src := llvmCLI(t, root, "bind api.h --contracts handles.json")
		writeV26(t, root, "src/main.fy", src+"\nmain() -> i32 { return 42 }\n")
		llvmCLI(t, root, "check")
	}
}
