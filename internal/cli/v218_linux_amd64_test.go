package cli

import (
	"os"
	"strings"
	"testing"
)

func TestV218Arithmetic(t *testing.T) {
	const src = `@cpu(fma)
fused(x: vec[8, f32], y: vec[8, f32], z: vec[8, f32]) -> vec[8, f32] {
    return simd.fma(x, y, z)
}

@cpu(fma)
twice(x: vec[4, f64]) -> vec[4, f64] {
    return simd.fma(x, x, x)
}

@cpu(avx2)
sat(x: vec[32, u8], y: vec[32, u8]) -> usize {
    return simd.mask_bits(simd.add_sat(x, y))
}

@cpu(avx2)
permute(x: vec[8, f32], idx: vec[8, i32]) -> vec[8, f32] {
    return simd.shuffle(x, idx)
}

main() -> i32 {
    a: vec[32, u8] = simd.splat(230)
    b: vec[32, u8] = simd.splat(40)
    assert(simd.extract(simd.add_sat(a, b), 31) == 255)
    assert(simd.mask_bits(a) == 4294967295)
    assert(simd.reduce_add(simd.sub_sat(b, a)) == 0)
    c: vec[8, i32] = simd.splat(2147483647)
    d: vec[8, i32] = simd.splat(1)
    neg := c + d
    assert(simd.extract(simd.add_sat(c, d), 0) == 2147483647)
    assert(simd.mask_bits(simd.sub_sat(neg, d)) == 255)
    assert(simd.mask_bits(simd.min(c, neg)) == 255)
    assert(simd.mask_bits(simd.max(c, neg)) == 0)
    assert(simd.reduce_add(simd.shuffle(c, neg)) == 0)
    x: vec[8, f32] = simd.splat(4097.0)
    y: vec[8, f32] = simd.splat(16785408.0)
    zero: vec[8, f32] = simd.splat(0.0)
    assert(simd.reduce_add(x * x - y) == 0.0)
    assert(simd.extract(simd.min(x, y), 0) == 4097.0)
    assert(simd.mask_bits(zero - x) == 255)
    assert(simd.extract(simd.shuffle(x, d), 0) == 4097.0)
    if cpu.has(avx2) {
        assert(sat(a, b) == 4294967295)
        assert(simd.extract(permute(x, d), 0) == 4097.0)
        assert(simd.reduce_add(permute(x, c)) == 0.0)
    }
    if cpu.has(fma) {
        assert(cpu.has(avx2))
        k: vec[4, f64] = simd.splat(2.0)
        assert(simd.reduce_add(twice(k)) == 24.0)
        assert(simd.reduce_add(fused(x, x, zero - y)) == 8.0)
    }
    return 0
}
`
	differentialV25(t, src, 0, "")
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", src)
	ir := llvmCLI(t, root, "emit --ir")
	for _, part := range []string{"llvm.fma.v8f32", "llvm.x86.avx2.permd", "llvm.uadd.sat.v32i8", "llvm.vector.reduce.add.v8i32"} {
		if !strings.Contains(ir, part) {
			t.Fatal(part)
		}
	}
	for _, bad := range []string{strings.Replace(src, "@cpu(fma)", "@cpu(avx2)", 1), strings.Replace(src, "if cpu.has(fma)", "if cpu.has(avx2)", 1), strings.Replace(src, "simd.min(x, y)", "simd.add_sat(x, y)", 1)} {
		writeV26(t, root, "src/main.fy", bad)
		if code, _, _ := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics {
			t.Fatal(code, bad)
		}
	}
}

func TestV218GatherAndTail(t *testing.T) {
	root, _ := llvmProject(t)
	bench, err := os.ReadFile("../../tools/benchmarks/native/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	_, tail, ok := strings.Cut(string(bench), "@cpu(avx2)")

	if !ok {
		t.Fatal("missing AVX2 benchmark")
	}
	kernels, _, found := strings.Cut(tail, "unsafe invert")
	if !found {
		t.Fatal("missing end of vector kernels")
	}
	src := `@ffi_unchecked
extern C data() -> *i32

@cpu(avx2)` + kernels + `@cpu(avx2)
gather(p: *i32, idx: vec[8, i32]) -> vec[8, i32] {
    unsafe { return simd.gather_i32x8(p, idx, 3) }
}

main() -> i32 {
    unsafe {
        p := data()
        idx := simd.load_unaligned_i32x8(ptr_offset(p, 11))
        a := simd.gather_i32x8(p, idx, 3)
        assert(simd.reduce_add(a) == 9)
        assert(simd.mask_bits(idx) == 2)
        assert(simd.extract(simd.shuffle(a, idx), 5) == 0)
        assert(simd.extract(simd.shuffle(a, idx), 3) == 3)
        assert(simd.extract(a, 0) == 3)
        assert(simd.extract(a, 1) == 0)
        assert(simd.extract(a, 2) == 0)
        assert(simd.reduce_add(simd.gather_i32x8(p, idx, 0)) == 0)
        if cpu.has(avx2) {
            assert(simd.mask_bits(simd.equal(a, gather(p, idx))) == 255)
        }
        assert(vector_sum(p, 0) == 0)
        assert(vector_sum(p, 7) == 28)
        assert(vector_sum(p, 8) == 36)
        assert(vector_sum(p, 11) == 66)
    }
    return 0
}
`
	writeV26(t, root, "src/main.fy", src)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["data.c"]}`)
	writeV26(t, root, "data.c", `#include <stdint.h>
int32_t *data(void){static int32_t a[]={1,2,3,4,5,6,7,8,9,10,11,2,-1,3,0,1,2,999,8};return a;}`)
	for _, kind := range []string{"c", "native"} {
		llvmCLI(t, root, "build --release --backend "+kind)
		runNativeV26(t, root, targetsV25()[0], 0)
	}
}

func TestV218GatherChecks(t *testing.T) {
	root, _ := llvmProject(t)
	const src = `main() -> i32 {
    var x := 1
    idx: vec[8, i32] = simd.splat(0)
    unsafe {
        p := edit x as *i32
        v := simd.gather_i32x8(p, idx, 2)
        return simd.extract(v, 0)
    }
}
`
	writeV26(t, root, "src/main.fy", src)
	if code, _, err := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(err, "gather exceeds known storage") {
		t.Fatal(code, err)
	}
	writeV26(t, root, "src/main.fy", strings.Replace(src, "idx, 2", "idx, 1", 1))
	llvmCLI(t, root, "check")
}
