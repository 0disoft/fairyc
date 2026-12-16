package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type timingV212 struct {
	timingV27
	Schema            string
	Workers, CReused  int
	CWorkNs, IRWorkNs int64
}

func buildV212(t *testing.T, root, options string) timingV212 {
	t.Helper()
	code, _, diag := runForTest(strings.Fields("build --backend native --cache --timings --jobs "+options), root)
	var r timingV212
	if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || r.Schema != "fairyc.llvm-build-timings/v2" {
		t.Fatal(code, diag)
	}
	return r
}

func TestV212Layouts(t *testing.T) {
	root, src := llvmProject(t)
	if r := buildV212(t, root, "1"); r.Compiled != 3 || r.Workers != 1 || r.IRWorkNs <= 0 {
		t.Fatal(r)
	}
	unrelated := "@layout(C)\nstruct Other {\n    v: i64\n}\n"
	writeV26(t, root, "src/main.fy", unrelated+src)
	if r := buildV212(t, root, "4"); r.IRReused != 3 || r.Reused != 3 || r.Compiled != 0 || r.Links != 1 {
		t.Fatal(r)
	}
	changed := strings.Replace(src, "x: i32\n    y: i32", "y: i32\n    x: i32", 1)
	writeV26(t, root, "src/main.fy", unrelated+changed)
	if r := buildV212(t, root, "4"); r.IRReused != 1 {
		t.Fatal(r)
	}
	llvmStatus(t, filepath.Join(root, "build/native-backend"), 42)
	if out := llvmCLI(t, root, "inspect --cost --function step"); !strings.Contains(out, `"layoutDependencies":["$p1::main::Pair"]`) {
		t.Fatal(out)
	}
}

func TestV212TransitiveABI(t *testing.T) {
	root, _ := llvmProject(t)
	const source = `@layout(C)
struct Inner {
    n: i32
}
@layout(C)
struct Outer {
    child: Inner
}
forward(p: Outer) -> Outer {
    return p
}
wrap(p: Outer) -> Outer {
    return forward(p)
}
main() -> i32 {
    return 0
}
`
	writeV26(t, root, "src/main.fy", source)
	buildV212(t, root, "1")
	writeV26(t, root, "src/main.fy", strings.Replace(source, "n: i32", "n: i64", 1))
	if r := buildV212(t, root, "2"); r.IRReused != 1 || r.Compiled != 2 {
		t.Fatal(r)
	}
}

func TestV212Companion(t *testing.T) {
	root, _ := llvmProject(t)
	const src = "extern C code() -> i32\nmain() -> i32 {\n    unsafe {\n        return code() + 1\n    }\n}\n"
	writeV26(t, root, "src/main.fy", src)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["bridge.c","extra.c"]}`)
	writeV26(t, root, "bridge.c", "#include \"code.h\"\nint code(void){ return CODE; }\n")
	writeV26(t, root, "extra.c", "int extra(void){ return 1; }\n")
	writeV26(t, root, "code.h", "#include \"inner.h\"\n")
	writeV26(t, root, "inner.h", "#define CODE 3\n")
	if r := buildV212(t, root, "4"); r.CCompiled != 2 || r.CWorkNs <= 0 || r.Workers > 3 {
		t.Fatal(r)
	}
	writeV26(t, root, "src/main.fy", strings.Replace(src, "+ 1", "+ 2", 1))
	if r := buildV212(t, root, "1"); r.CReused != 2 || r.CCompiled != 0 || r.Compiled != 1 || r.Links != 1 {
		t.Fatal(r)
	}
	if r := buildV212(t, root, "2"); r.FinalCache != "hit" || r.Workers+r.Links+r.CCompiled+r.Compiled != 0 || r.CReused != 2 {
		t.Fatal(r)
	}
	llvmStatus(t, filepath.Join(root, "build/native-backend"), 5)
	writeV26(t, root, "inner.h", "#define CODE 7\n")
	if r := buildV212(t, root, "2"); r.CCompiled != 1 || r.CReused != 1 || r.Links != 1 {
		t.Fatal(r)
	}
	llvmStatus(t, filepath.Join(root, "build/native-backend"), 9)
	if r := buildV212(t, root, "2 --release"); r.CCompiled != 2 || r.CReused != 0 {
		t.Fatal(r)
	}
	writeV26(t, root, "extra.c", "int extra(void){ return 2; }\n")
	if r := buildV212(t, root, "2 --release"); r.CCompiled != 1 || r.CReused != 1 {
		t.Fatal(r)
	}
	if err := os.Remove(filepath.Join(root, "inner.h")); err != nil {
		t.Fatal(err)
	}
	if c, _, e := runForTest(strings.Fields("build --backend native --cache --jobs 4"), root); c == 0 || !strings.Contains(e, "inner.h") {
		t.Fatal(c, e)
	}
}

func TestV212JobOptions(t *testing.T) {
	root, _ := llvmProject(t)
	for _, args := range []string{"inspect --jobs 1", "build --backend native --jobs 2", "build --backend native --cache --jobs 0", "build --backend native --cache --jobs 17", "build --backend native --cache --jobs 1 --jobs 2"} {
		if code, _, _ := runForTest(strings.Fields(args), root); code != ExitInvalidInvocation {
			t.Error(args, code)
		}
	}
}

func TestV212PreprocessorInputs(t *testing.T) {
	root, _ := llvmProject(t)
	const src = "extern C code() -> i32\nmain() -> i32 {\n    unsafe {\n        return code()\n    }\n}\n"
	writeV26(t, root, "src/main.fy", src)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["bridge.c"]}`)
	writeV26(t, root, "bridge.c", "#include \"choose.h\"\nint code(void){return VALUE;}\n")
	writeV26(t, root, "choose.h", "#if __has_include(\"override.h\")\n#include \"override.h\"\n#else\n#define VALUE 4\n#endif\n")
	if r := buildV212(t, root, "2"); r.CCompiled != 1 {
		t.Fatal(r)
	}
	if r := buildV212(t, root, "2"); r.CReused != 1 || r.CCompiled != 0 || r.FinalCache == "hit" {
		t.Fatal(r)
	}
	if r := buildV212(t, root, "2"); r.FinalCache != "revalidated" || r.Links != 0 || r.CCompiled != 0 {
		t.Fatal(r)
	}
	writeV26(t, root, "override.h", "#define VALUE 7\n")
	if r := buildV212(t, root, "2"); r.CCompiled != 1 || r.CReused != 0 {
		t.Fatal(r)
	}
	llvmStatus(t, filepath.Join(root, "build/native-backend"), 7)
	writeV26(t, root, "override.h", "#define VALUE (__TIME__[0])\n")
	for range 2 {
		if r := buildV212(t, root, "2"); r.CCompiled != 1 || r.CReused != 0 || r.FinalCache == "hit" {
			t.Fatal(r)
		}
	}
}
