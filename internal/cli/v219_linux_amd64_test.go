package cli

import (
	"strings"
	"testing"
)

func TestV219Masks(t *testing.T) {
	const src = `@cpu(avx512f)
pack(x: vec[16, i32], bits: usize) -> vec[16, i32] {
    return simd.compress(x, bits)
}

@cpu(avx512f)
unpack(x: vec[16, i32], bits: usize) -> vec[16, i32] {
    return simd.expand(x, bits)
}

@cpu(avx512bw)
pick(x: vec[64, u8], y: vec[64, u8], bits: usize) -> vec[64, u8] {
    return simd.mask_select(x, y, bits)
}

main() -> i32 {
    assert(simd.tail_mask_i32x16(0) == 0)
    assert(simd.tail_mask_i32x16(3) == 7)
    assert(simd.tail_mask_i32x16(20) == 65535)
    assert(simd.tail_mask_f64x8(8) == 255)
    a: vec[64, u8] = simd.splat(255)
    b: vec[64, u8] = simd.splat(0)
    all := simd.tail_mask_u8x64(64)
    assert(all == simd.mask_bits(a))
    assert(simd.tail_mask_u8x64(65) == all)
    assert(simd.extract(simd.mask_select(a, b, all), 63) == 255)
    if cpu.has(avx512bw) {
        assert(simd.mask_bits(pick(a, b, all)) == all)
    }
    x: vec[16, i32] = simd.splat(7)
    y: vec[16, i32] = simd.splat(2)
    mixed := simd.mask_select(x, y, 32769)
    packed := simd.compress(mixed, 32773)
    assert(simd.extract(packed, 0) == 7)
    assert(simd.extract(packed, 1) == 2)
    assert(simd.extract(packed, 2) == 7)
    assert(simd.extract(packed, 3) == 0)
    assert(simd.reduce_add(simd.compress(x, 0)) == 0)
    restored := simd.expand(packed, 32773)
    assert(simd.extract(restored, 2) == 2)
    assert(simd.extract(restored, 1) == 0)
    assert(simd.extract(restored, 15) == 7)
    if cpu.has(avx512f) {
        assert(simd.mask_bits(simd.equal(pack(mixed, 32773), packed)) == 65535)
        assert(simd.mask_bits(simd.equal(unpack(packed, 32773), restored)) == 65535)
    }
    f: vec[8, f64] = simd.splat(1.5)
    assert(simd.reduce_add(simd.expand(simd.compress(f, 129), 129)) == 3.0)
    return 0
}
`
	differentialV25(t, src, 0, "")
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", src)
	for name, inst := range map[string]string{"pack": "vpcompressd", "unpack": "vpexpandd"} {
		asm := llvmCLI(t, root, "inspect src/main.fy --asm --release --function "+name)
		if !strings.Contains(asm, inst) {
			t.Fatal(asm)
		}
	}
}

func TestV219MaskedMemory(t *testing.T) {
	const src = `@ffi_unchecked
extern C data() -> *i32

@cpu(avx512f)
copy_active(p: *i32, dst: *i32, bits: usize) {
    unsafe {
        x := simd.masked_load_i32x16(p, bits)
        simd.masked_store_i32x16(dst, x, bits)
    }
}

main() -> i32 {
    unsafe {
        p := data()
        dst := ptr_offset(p, 3)
        tail := simd.masked_load_i32x16(p, 5)
        assert(simd.reduce_add(tail) == 10)
        assert(simd.extract(tail, 1) == 0)
        assert(simd.extract(tail, 2) == 6)
        simd.masked_store_i32x16(dst, tail, 0)
        assert(dst[0] == 9)
        simd.masked_store_i32x16(dst, tail, 5)
        assert(dst[0] == 4 && dst[1] == 8 && dst[2] == 6)
        if cpu.has(avx512f) {
            copy_active(p, dst, 2)
            assert(dst[0] == 4 && dst[1] == 5 && dst[2] == 6)
        }
    }
    return 0
}
`
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", src)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["data.c"]}`)
	writeV26(t, root, "data.c", `#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include <stdint.h>
#include <stdlib.h>
#include <sys/mman.h>
#include <unistd.h>
int32_t *data(void) {
    long page = sysconf(_SC_PAGESIZE);
    if (page < 24) abort();
    uint8_t *base = mmap(NULL, 2*page, PROT_READ|PROT_WRITE,
                         MAP_PRIVATE|MAP_ANONYMOUS, -1, 0);
    if (base == MAP_FAILED || mprotect(base+page, page, PROT_NONE)) abort();
    int32_t *p = (int32_t *)(base+page)-6;
    for (int i=0;i<3;i++) { p[i]=4+i; p[i+3]=9-i; }
    return p;
}`)
	for _, kind := range []string{"c", "native"} {
		llvmCLI(t, root, "build --release --backend "+kind)
		runNativeV26(t, root, targetsV25()[0], 0)
	}
	asm := llvmCLI(t, root, "inspect src/main.fy --asm --release --function copy_active")
	if strings.Count(asm, "%k") < 2 || !strings.Contains(asm, "{z}") {
		t.Fatal(asm)
	}
}

func TestV219MaskChecks(t *testing.T) {
	const src = `main() -> i32 {
    var x := 42
    unsafe {
        p := edit x as *i32
        a := simd.masked_load_i32x16(p, 1)
        simd.masked_store_i32x16(p, a, 1)
        return simd.extract(a, 0)
    }
}
`
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", src)
	llvmCLI(t, root, "check")
	for _, tc := range []struct{ from, to, want string }{
		{"p, 1", "p, 0b1001", "16 live bytes"},
		{"p, a, 1", "p, a, 0x2", "8 live bytes"},
		{"p, 1", "p, simd.tail_mask_i32x16(2)", "64 live bytes"},
		{"i32x16", "i32x8", ""},
	} {
		writeV26(t, root, "src/main.fy", strings.Replace(src, tc.from, tc.to, 1))
		if code, _, err := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(err, tc.want) {
			t.Fatal(tc, code, err)
		}
	}
}
