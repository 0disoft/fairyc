package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestV269Private(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `extern C probe() -> i32
answer() -> i32 { return 40 }
main() -> i32 { return unsafe { probe() } }
`)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["bridge.c"],"privateFunctions":["main::answer"]}`)
	writeV26(t, root, "fairy.native-inputs.json", `{"schema":"fairyc.native-inputs/v1","headers":["local.h"]}`)
	writeV26(t, root, "bridge.c", `#define FY_PROJECT_PRIVATE_BINDINGS
#include "fy_bootstrap.h"
#include "local.h"
int32_t probe(void){return fy_private_fn_6d61696e3a3a616e73776572()+VALUE;}`)
	writeV26(t, root, "local.h", "#define VALUE 2\n")
	llvmCLI(t, root, "lock")
	sum := strings.TrimSpace(llvmCLI(t, root, "inspect --native-inputs"))
	cmd := "build --backend native --release --locked --input-digest " + sum
	llvmCLI(t, root, cmd)
	llvmStatus(t, filepath.Join(root, "build/native-backend"), 42)
	writeV26(t, root, "local.h", "#define VALUE 3\n")
	if code, _, msg := runForTest(strings.Fields(cmd), root); code == 0 || !strings.Contains(msg, "digest mismatch") {
		t.Fatal(code, msg)
	}
	llvmStatus(t, filepath.Join(root, "build/native-backend"), 42)
}

func TestV269PrivateRecords(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
struct State {
    ready: bool
    n: usize
}
step(s: State) -> State {
    return State { ready: !s.ready, n: s.n + 1 }
}
main() -> i32 {
    s := step(State { ready: false, n: 41 })
    assert(s.ready && s.n == 42)
    return 42
}
`)
	for _, id := range targetsV25() {
		llvmCLI(t, root, "build --release --backend native --target "+string(id))
		runNativeV26(t, root, id, 42)
	}
}
func TestV269Map(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `
@cpu(auto)
pick(data: view []u8) -> u8 { return data[0] }
main() -> i32 {
    assert(pick(b"*") == 42)
    return 42
}
`)
	s := llvmCLI(t, root, `emit --ir --dispatch-map {"$p1::main::pick":8192}`)
	if !strings.Contains(s, "icmp uge i64 %extent, 8192") {
		t.Fatal(s)
	}
}
