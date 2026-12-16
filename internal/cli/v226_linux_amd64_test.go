package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const vectorLoop = `flip(a: *i32, n: usize) {
    var i: usize = 0
    unsafe {
        for i < n {
            a[i] = a[i] ^ 255
            i += 1
        }
    }
}

@ffi_unchecked
extern C data() -> *i32

main() -> i32 {
    unsafe {
        p := data()
        flip(p, 4097)
        assert(p[4096] == 255)
        return p[0]
    }
}
`

func TestV226Induction(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", vectorLoop)
	if ir := llvmCLI(t, root, "emit --ir"); strings.Contains(ir, "llvm.uadd.with.overflow") {
		t.Fatal(ir)
	}
	if info := llvmCLI(t, root, "inspect --release --function flip --vectorization"); !strings.Contains(info, "loop-vectorize:Vectorized") {
		t.Fatal(info)
	}
	for _, change := range []string{"i += 2", "i = n\n            i += 1"} {
		writeV26(t, root, "src/main.fy", strings.Replace(vectorLoop, "i += 1", change, 1))
		if ir := llvmCLI(t, root, "emit --ir"); !strings.Contains(ir, "llvm.uadd.with.overflow") {
			t.Fatal(ir)
		}
	}
}

func TestV227Auto(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", "@cpu(auto)\n"+vectorLoop)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["data.c"]}`)
	writeV26(t, root, "data.c", `#include <stdint.h>
int32_t *data(void){static int32_t a[4097]={213}; return a;}`)
	for arch, probe := range map[string]string{"x86_64": "avx512f", "aarch64": "sve2", "riscv64": "rvv"} {
		ir := llvmCLI(t, root, "emit --ir --target "+arch+"-linux-gnu")
		if !strings.Contains(ir, "call i32 @fy_cpu_has_"+probe+"()") || !strings.Contains(ir, ".base(") {
			t.Fatal(ir)
		}
	}
	for _, kind := range []string{"native", "c"} {
		llvmCLI(t, root, "build --backend "+kind+" --release")
		runNativeV26(t, root, targetsV25()[0], 42)
	}
}

func TestV228OptimizationModes(t *testing.T) {
	root, _ := llvmProject(t)
	for _, args := range []string{"build --lto full", "build --release --lto other", "build --release --backend c --pgo-generate", "build --release --pgo-use p --pgo-generate", "build --release --target riscv64-linux-gnu --lto thin"} {
		if code, _, _ := runForTest(strings.Fields(args), root); code != ExitInvalidInvocation {
			t.Fatal(args, code)
		}
	}
	if code, _, _ := runForTest(strings.Fields("build --release --pgo-use missing.profdata"), root); code == 0 {
		t.Fatal("missing profile accepted")
	}
	if os.Getenv("FAIRYC_PGO") == "1" {
		raw := filepath.Join(root, "train.profraw")
		t.Setenv("LLVM_PROFILE_FILE", raw)
		llvmCLI(t, root, "build --release --pgo-generate")
		runNativeV26(t, root, targetsV25()[0], 42)
		llvmCLI(t, root, "profile merge train.profraw --output merged.profdata")
		if s := llvmCLI(t, root, "profile inspect merged.profdata"); !strings.Contains(s, "Total functions") {
			t.Fatal(s)
		}
		const flags = "--release --lto thin --pgo-use merged.profdata"
		if r := buildV27(t, root, flags); r.Links != 1 {
			t.Fatal(r)
		}
		if r := buildV27(t, root, flags); r.FinalCache != "hit" || r.Compiled+r.CCompiled+r.Links != 0 {
			t.Fatal(r)
		}
		writeV26(t, root, "merged.profdata", "invalid")
		if code, _, _ := runForTest(strings.Fields("build --backend native --cache "+flags), root); code == 0 {
			t.Fatal("changed profile reused")
		}
		runV25(t, 0, "llvm-profdata", "merge", raw, "-o", filepath.Join(root, "train.profdata"))
		for _, mode := range []string{"thin", "full"} {
			llvmCLI(t, root, "build --release --lto "+mode+" --pgo-use train.profdata")
			runNativeV26(t, root, targetsV25()[0], 42)
		}
	}
}
