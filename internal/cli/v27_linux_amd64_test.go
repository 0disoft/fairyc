package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type timingV27 struct {
	FinalCache                                   string
	Compiled, Reused, IRReused, CCompiled, Links int
	FrontendNs, GenerationNs, TotalNs            int64
}

func buildV27(t *testing.T, root, options string) timingV27 {
	t.Helper()
	code, out, diag := runForTest(strings.Fields("build --backend native --cache --timings "+options), root)
	var r timingV27
	if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || !strings.Contains(out, "built:") || r.TotalNs <= 0 {
		t.Fatalf("%d %s %s", code, out, diag)
	}
	return r
}
func TestV27Final(t *testing.T) {
	root, src := llvmProject(t)
	cc, err := exec.LookPath("clang")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := filepath.Join(bin, "clang")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho call >> '"+log+"'\nexec '"+cc+"' \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, id := range targetsV25() {
		opts := "--target " + string(id)
		if r := buildV27(t, root, opts); r.Links != 1 || r.Compiled != 3 {
			t.Fatal(r)
		}
		if err := os.Remove(log); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(root, "build")); err != nil {
			t.Fatal(err)
		}
		if r := buildV27(t, root, opts); r.FinalCache != "hit" || r.Compiled+r.CCompiled+r.Links != 0 || r.FrontendNs+r.GenerationNs != 0 {
			t.Fatal(r)
		}
		if _, err := os.Stat(log); !os.IsNotExist(err) {
			t.Fatal("invoked clang on hit")
		}
		runNativeV26(t, root, id, 42)
		if r := buildV27(t, root, opts+" --release"); r.Links != 1 || r.IRReused != 3 {
			t.Fatal(r)
		}
		writeV26(t, root, "src/main.fy", strings.Replace(src, "fib(8) * 2", "fib(8) * 3", 1))
		if r := buildV27(t, root, opts); r.Links != 1 || r.Compiled != 1 || r.IRReused != 2 {
			t.Fatal(r)
		}
		runNativeV26(t, root, id, 63)
		writeV26(t, root, "src/main.fy", src)
	}
}
func TestV27Headers(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", "extern C code() -> i32\nmain() -> i32 {\n    unsafe {\n        return code()\n    }\n}\n")
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["bridge.c"]}`)
	writeV26(t, root, "bridge.c", "#include \"code.h\"\nint code(void){ return CODE; }\n")
	writeV26(t, root, "code.h", "#define CODE 3\n")

	buildV27(t, root, "")
	if r := buildV27(t, root, ""); r.FinalCache != "hit" || r.CCompiled+r.Links != 0 {
		t.Fatal(r)
	}
	path := filepath.Join(root, "code.h")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	writeV26(t, root, "code.h", "#define CODE 8\n")
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if r := buildV27(t, root, ""); r.FinalCache != "native_changed" || r.CCompiled != 1 || r.Links != 1 {
		t.Fatal(r)
	}
	llvmStatus(t, filepath.Join(root, "build/native-backend"), 8)
	if !strings.Contains(llvmCLI(t, root, "inspect --cost"), `"heapSites":null`) {
		t.Fatal("unknown C cost")
	}
}
func TestV27Bounds(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `main() -> i32 {
    a: [2]i32 = [3, 5]
    return a[1]
}
`)
	out := llvmCLI(t, root, "inspect --bounds --release")
	if !strings.Contains(out, `"boundsChecks":1`) || !strings.Contains(out, `"optimizedBoundsTrapSites":0`) {
		t.Fatal(out)
	}
}
