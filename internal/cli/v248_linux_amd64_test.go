package cli

import (
	"strings"
	"testing"
)

func TestV248Contracts(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "api.h", "struct Pair { int x; int y; }; enum Mode { Off, On }; int start(void **p); int stop(void *p);")
	s := llvmCLI(t, root, "bind api.h --review")
	for _, part := range []string{"@layout(C)", "enum Mode", "**void"} {
		if !strings.Contains(s, part) {
			t.Fatal(s)
		}
	}
	writeV26(t, root, "handles.json", `{"schema":"fairyc.handles/v1","resources":[{"type":"DB","factory":"open","acquire":"start","release":"stop","output":"out_owned","consume":"consume"}]}`)
	src := llvmCLI(t, root, "bind api.h --contracts handles.json")
	if !strings.Contains(src, "@ffi_out_owned(output)") || !strings.Contains(src, "stop(self.handle)") {
		t.Fatal(src)
	}
	writeV26(t, root, "api.h", "int start(void *p); int stop(void *p);")
	if code, _, _ := runForTest(strings.Fields("bind api.h --contracts handles.json"), root); code == 0 {
		t.Fatal("accepted drift")
	}
}
