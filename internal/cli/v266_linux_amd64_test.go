package cli

import (
	"strings"
	"testing"
)

func TestV266Contracts(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "api.h", `
#ifdef __riscv
struct Sample { int v; };
#else
struct Sample { long v; };
#endif
typedef struct db Db;
Db *start(void);
void stop(Db *);
int fd_open(void);
int fd_close(int);
`)
	s := llvmCLI(t, root, "bind api.h --review --target riscv64-linux-gnu --compare-target x86_64-linux-gnu")
	for _, part := range []string{`"sizeBits":32`, `"sizeBits":64`, `"sameDeclarationsAndLayouts":false`} {
		if !strings.Contains(s, part) {
			t.Fatal(s)
		}
	}
	writeV26(t, root, "handles.json", `
{"schema":"fairyc.handles/v2","resources":[{"type":"DB","factory":"open","acquire":"start","release":"stop","pointee":"struct db","effects":["network"],"output":"owned","consume":"consume"},{"type":"File","factory":"create","acquire":"fd_open","release":"fd_close","effects":["filesystem"],"output":"descriptor","consume":"consume"}]}
`)
	src := llvmCLI(t, root, "bind api.h --contracts handles.json")
	if !strings.Contains(src, "@effects(network)") || !strings.Contains(src, "fd_close(self.fd)") {
		t.Fatal(src)
	}
	writeV26(t, root, "src/main.fy", src+"\nmain() -> i32 { return 42 }\n")
	llvmCLI(t, root, "check")
}
