package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV220AArch64(t *testing.T) {
	root, _ := llvmProject(t)
	const flags = " --target aarch64-linux-gnu"
	ir := llvmCLI(t, root, "emit --ir"+flags)
	if !strings.Contains(ir, "aarch64-linux-gnu") {
		t.Fatal(ir)
	}
	asm := llvmCLI(t, root, "inspect --function fib --asm --registers"+flags)
	if !strings.Contains(asm, "w0") {
		t.Fatal(asm)
	}
	if os.Getenv("FAIRYC_ARM64") == "1" {
		llvmCLI(t, root, "build --backend native --release"+flags)
		runV25(t, 42, "qemu-aarch64", filepath.Join(root, "build/aarch64-linux-gnu/native-backend"))
	}
}

func TestV221ByteDot(t *testing.T) {
	const src = `@cpu(dotprod)
product(a: vec[16, u8], b: vec[16, u8]) -> u32 {
    return simd.dot_u8(a, b)
}
main() -> i32 {
    a: vec[16, u8] = simd.splat(255)
    assert(simd.dot_u8(a, a) == 1040400)
    assert(simd.reduce_add(simd.shuffle(a, a)) == 0)
    if cpu.has(dotprod) { assert(product(a, a) == 1040400) }
    return 42
}
`
	differentialV25(t, src, 42, "")
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", src)
	if asm := llvmCLI(t, root, "emit --asm --release --target aarch64-linux-gnu"); !strings.Contains(asm, "udot") {
		t.Fatal(asm)
	}
}

func TestV222Scalable(t *testing.T) {
	root, _ := llvmProject(t)
	for _, file := range []string{"src/main.fy", "data.c", "fairy.linux.json"} {
		data, err := os.ReadFile(filepath.Join("../../examples/scalable_bytes", file))
		if err != nil {
			t.Fatal(err)
		}
		writeV26(t, root, file, string(data))
	}
	for _, kind := range []string{"native", "c"} {
		llvmCLI(t, root, "build --backend "+kind+" --release")
		runV25(t, 42, filepath.Join(root, "build/native-backend"))
	}
	if os.Getenv("FAIRYC_V25_RV64") == "1" {
		llvmCLI(t, root, "build --backend native --target riscv64-linux-gnu --release")
		for _, cfg := range []string{"v=false", "v=true,vlen=128", "v=true,vlen=256", "v=true,vlen=512"} {
			runV25(t, 42, "qemu-riscv64", "-cpu", "rv64,"+cfg, filepath.Join(root, "build/riscv64-linux-gnu/native-backend"))
		}
	}
	if os.Getenv("FAIRYC_ARM64") == "1" {
		llvmCLI(t, root, "build --backend native --target aarch64-linux-gnu --release")
		for _, cpu := range []string{"max,sve=off", "max,sve-max-vq=1", "max,sve-max-vq=4"} {
			runV25(t, 42, "qemu-aarch64", "-cpu", cpu, filepath.Join(root, "build/aarch64-linux-gnu/native-backend"))
		}
	}
}

func TestV224Assembly(t *testing.T) {
	root, _ := llvmProject(t)
	const src = `main() -> i32 {
    a := 45
    b := 3
    var result := 0
    unsafe {
        asm aarch64 {
            "sub {result}, {a}, {b}"
            in a
            in b
            out result
            clobber x9
            memory barrier
        }
    }
    return result
}
`
	for _, tc := range []struct{ arch, reg, op string }{{"aarch64", "x9", "sub"}, {"riscv64", "t0", "mul"}} {
		s := strings.NewReplacer("aarch64", tc.arch, "x9", tc.reg, "sub", tc.op).Replace(src)
		writeV26(t, root, "src/main.fy", s)
		flags := " --target " + tc.arch + "-linux-gnu"
		if tc.arch == "aarch64" && os.Getenv("FAIRYC_ARM64") == "1" {
			code := llvmCLI(t, root, "experimental emit-workspace-c"+flags)
			writeV26(t, root, "test.c", code)
			runV25(t, 0, "aarch64-linux-gnu-gcc", "-O3", "-c", filepath.Join(root, "test.c"), "-o", filepath.Join(root, "test.o"))
		}
		if ir := llvmCLI(t, root, "emit --ir"+flags); !strings.Contains(ir, "~{"+tc.reg+"}") || !strings.Contains(ir, "~{memory}") {
			t.Fatal(ir)
		}
		llvmCLI(t, root, "emit --asm"+flags)
		writeV26(t, root, "src/main.fy", strings.Replace(s, tc.reg, "sp", 1))
		if code, _, _ := runForTest(strings.Fields("check --backend native"+flags), root); code != ExitSourceDiagnostics {
			t.Fatal(code)
		}
	}
}
