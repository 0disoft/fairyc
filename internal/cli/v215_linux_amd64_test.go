package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestV215Wide(t *testing.T) {
	data, err := os.ReadFile("../../examples/hardware_wide/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	differentialV25(t, src, 42, "")
	// Exercise the same wide calling convention on AVX2-only hosts.
	differentialV25(t, strings.NewReplacer("avx512bw", "avx2", "avx512f", "sse2").Replace(src), 42, "")
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", src)
	llvmCLI(t, root, "fmt --check --workspace")
	ir := llvmCLI(t, root, "emit --ir")
	for _, needle := range []string{"<64 x i8>", "<16 x float>", "<8 x double>", `"target-features"="+avx512f,+avx512bw"`, "(ptr %ret, ptr %a0)", "call i32 @fy_cpu_has_avx512bw()", "call i32 @fy_cpu_has_avx512f()"} {
		if !strings.Contains(ir, needle) {
			t.Fatal(needle)
		}
	}
	for _, bad := range []string{
		strings.Replace(src, "cpu.has(avx512bw)", "cpu.has(avx512f)", 1),
		strings.Replace(src, "cpu.has(avx512bw)", "true", 1),
		strings.ReplaceAll(src, "avx512bw", "sve2"),
		strings.ReplaceAll(src, "avx512bw", "unknown"),
		strings.Replace(src, "vec[64, u8]", "vec[65, u8]", 1),
		strings.Replace(src, "vec[16, f32]", "vec[auto, f32]", 1),
	} {
		writeV26(t, root, "src/main.fy", bad)
		if code, _, _ := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics {
			t.Fatalf("invalid source returned %d: %s", code, bad)
		}
	}
}

func TestV215Queries(t *testing.T) {
	root, _ := llvmProject(t)
	const src = `main() -> i32 {
    if cpu.has(avx512bw) { assert(cpu.has(avx512f)) }
    if cpu.has(avx512dq) { assert(cpu.has(avx512f)) }
    if cpu.has(avx512vl) { assert(cpu.has(avx512f)) }
    if cpu.has(avx512vnni) { assert(cpu.has(avx512f)) }
    assert(!cpu.has(sve))
    assert(!cpu.has(sve2))
    assert(!cpu.has(neon))
    return 0
}
`
	writeV26(t, root, "src/main.fy", src)
	for _, id := range targetsV25() {
		for _, kind := range []string{"c", "native"} {
			llvmCLI(t, root, "build --backend "+kind+" --release --target "+string(id))
			runNativeV26(t, root, id, 0)
		}
	}
	opts := "--release"
	buildV27(t, root, opts)
	if hit := buildV27(t, root, opts); hit.Compiled+hit.CCompiled+hit.Links != 0 {
		t.Fatalf("miss: %+v", hit)
	}
	writeV26(t, root, "src/main.fy", strings.Replace(src, "cpu.has(avx512bw)", "cpu.has(avx512f)", 1))
	if change := buildV27(t, root, opts); change.IRReused != 0 || change.Compiled == 0 {
		t.Fatalf("reused changed query: %+v", change)
	}
}

func TestV215Capabilities(t *testing.T) {
	for _, tc := range []struct {
		id, query   string
		specialized bool
	}{
		{"x86_64-linux-gnu", "avx512bw", true},
		{"riscv64-linux-gnu", "rvv", true},
		{"aarch64-linux-gnu", "sve2", false},
	} {
		var r struct {
			Targets []struct {
				Hardware struct {
					VectorWidths                []int
					CPUQueries, Specializations []string
				}
			}
		}
		out := llvmCLI(t, t.TempDir(), "capabilities --target "+tc.id+" --json")
		if json.Unmarshal([]byte(out), &r) != nil || len(r.Targets) != 1 {
			t.Fatal(out)
		}
		h := r.Targets[0].Hardware
		if !slices.Equal(h.VectorWidths, []int{128, 256, 512}) || !slices.Contains(h.CPUQueries, tc.query) || slices.Contains(h.Specializations, tc.query) != tc.specialized {
			t.Fatal(out)
		}
	}
}

func TestV215WideMemory(t *testing.T) {
	root, _ := llvmProject(t)
	const src = `main() -> i32 {
    var x: u8 = 4
    unsafe {
        p := edit x as *u8
        a: vec[64, u8] = simd.splat(1)
        simd.store_unaligned_u8x64(p, a)
    }
    return 0
}
`
	writeV26(t, root, "src/main.fy", src)
	if code, _, diag := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(diag, "requires 64 live bytes") {
		t.Fatal(code, diag)
	}
}
