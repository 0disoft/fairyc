package cli

import (
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"testing"
)

func TestSIMDNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;

fn u32x4 add_one(u32x4 input) {
    return simd::add(input, simd::splat_u32x4(1));
}

fn i32 main() {
    var u8[18] bytes = [0; 18];
    let ref mut u8[] data = ref mut bytes;
    unsafe {
        let p = ptr_offset(data as ptr mut u8, 1);
        write_unaligned<u32>(p, 41);
        let u32x4 a = simd::load_unaligned_u32x4(p);
        let result = add_one(a);
        simd::store_unaligned_u32x4(p, result);
        assert(read_unaligned<u32>(p) == 42);
        assert(simd::extract(result, 3) == 1);
    }
    assert(data[0] == 0 && data[17] == 0);
    unsafe {
        let source=b"0123456789abcdef" as ptr u8;
        let v=simd::load_unaligned_u8x16(source);
        let indexes=b"\x0f\x00\x10\xffabcdefghijkp" as ptr u8;
        let mapped=simd::shuffle(v,simd::load_unaligned_u8x16(indexes));
        assert(simd::extract(mapped,0)==102 && simd::extract(mapped,1)==48);
        assert(simd::extract(mapped,2)==0 && simd::extract(mapped,3)==0);
    }
    return 42;
}
`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestSIMDSafeParity(t *testing.T) {
	const source = `module main;
fn u32x4 inc(u32x4 a) { return simd::add(a,simd::splat_u32x4(1)); }
fn i32 main(){
    let u8x16 a=simd::splat_u8x16(255);
    let b=simd::splat_u8x16(2);
    assert(simd::extract(simd::add(a,b),15)==1);
    assert(simd::extract(simd::sub(b,a),0)==3);
    assert(simd::extract(simd::greater(a,b),3)==255);
    assert(simd::extract(simd::and(a,b),0)==2);
    assert(simd::extract(simd::or(a,b),0)==255);
    assert(simd::extract(simd::xor(a,b),0)==253);
    assert(simd::extract(simd::shuffle(a,b),0)==255);
    assert(simd::extract(simd::shuffle(b,a),0)==0);
    let i32x4 x=simd::splat(-1);
    let y=simd::splat_i32x4(1);
    let m=simd::greater(x,y);
    assert(simd::extract(simd::select(m,x,y),1)==1);
    assert(simd::extract(simd::equal(x,x),2)== -1);
    assert(simd::extract(simd::add(simd::splat_i32x4(2147483647),y),0)== -2147483648);
    let u32x4 high=simd::splat_u32x4(0xffffffff);
    assert(simd::extract(inc(high),0)==0);
    assert(simd::extract(simd::greater(high,inc(high)),0)==0xffffffff);
    assert(simd::extract(high,4)==0);
    return 42;
}`
	checked, err := workspacecompiler.Check(checkedIntegerConversionWorkspace(t, source))
	if err != nil || !checked.Verified {
		t.Fatalf("check: %v %+v %+v", err, checked.Semantic.Diagnostics, checked.Semantic.Unsupported)
	}
	out, err := interpreter.Execute(checked.MIR, tokenScannerEntry(t, checked))
	if err != nil || out.Kind != interpreter.OutcomeReturn || out.Value != 42 {
		t.Fatalf("interpreter: %v %+v", err, out)
	}
	root := writeWorkspaceSessionFixture(t, source)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestSIMDAlignedFFI(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
@ffi_unchecked unsafe extern C fn ptr mut u32 words();
unsafe extern C fn i32 observe();
fn i32 main(){
    unsafe {
        let p=words();
        let input=simd::load_u32x4(p);
        let mask=simd::greater(input,simd::splat_u32x4(2));
        let result=simd::select(mask,simd::add(input,simd::splat_u32x4(1)),input);
        simd::store_u32x4(p,result);
        return observe();
    }
}`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/words.c"]}`)
	writeWorkspaceFile(t, root, "native/words.c", `#include <stdint.h>
_Alignas(16) static uint32_t data[4] = {1,2,41,UINT32_MAX};
uint32_t *words(void) {return data;}
int32_t observe(void) {return data[0]==1 && data[1]==2 && data[2]==42 && data[3]==0 ? 42 : 1;}
`)
	for _, args := range [][]string{{"prepare", "--all"}, {"run", "--locked"}, {"run", "--release", "--locked"}} {
		want := 42
		if args[0] == "prepare" {
			want = 0
		}
		if code, out, diag := runForTest(args, root); code != want || diag != "" {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
}
