package cli

import (
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"testing"
)

func TestUnalignedNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
import std::bytes as bin;

fn Result<u32, usize> decode(ref u8[] data) {
    let u32 value = bin::read_u32_le(data, 1)?;
    return .ok(byte_swap(value));
}

fn i32 main() {
    var u8[6] data = [99, 1, 2, 3, 4, 88];
    let ref mut u8[] buf = ref mut data;
    assert(switch (decode(buf)) {
        case .ok(value): { value == 0x01020304 }
        case .err(_): { false }
    });
    unsafe {
        let p = ptr_offset(buf as ptr mut u8, 1);
        let u32 value = read_unaligned<u32>(p);
        write_unaligned<u32>(p, byte_swap(value));
    }
    assert(buf[0] == 99 && buf[1] == 4 && buf[4] == 1 && buf[5] == 88);
    assert(switch (bin::read_u32_be(buf, 3)) {
        case .ok(_): { false }
        case .err(offset): { offset == 3 }
    });
    unsafe {
        let ptr mut u8 p=buf as ptr mut u8;
        write_unaligned<u32>(ptr_offset(p,1),0xFEDCBA98);
        assert(read_unaligned<u32>(ptr_offset(p,1))==0xFEDCBA98);
        assert(p[0]==99 && p[5]==88);
        var i64 x=0;
        let addr=ref mut x as ptr mut i64;
        let bytes=ptr_cast<u8>(addr);
        write_unaligned<i64>(bytes,-123);
        assert(read_unaligned<i64>(bytes)== -123);
        assert(byte_swap(byte_swap(x))==x);
    }
    return 42;
}
`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestEndianSliceParity(t *testing.T) {
	const source = `module main;
fn i32 main(){
    let usize max=18446744073709551615;
    assert(switch(bytes::read_u32_le(b"abcd",max)){
        case .ok(_): { false }
        case .err(at): { at==max }
    });
    assert(switch(bytes::read_u32_be(b"abc",0)){
        case .ok(_): { false }
        case .err(at): { at==0 }
    });
    assert(switch(bytes::read_u32_be(b"X\xff\x80\x01\x02",1)){
        case .ok(v): { v==0xff800102 && byte_swap(v)==0x020180ff }
        case .err(_): { false }
    });
    assert(switch(bytes::read_u32_le(b"X\xff\x80\x01\x02",1)){
        case .ok(v): { v==0x020180ff }
        case .err(_): { false }
    });
    assert(byte_swap<u8>(255)==255);
    assert(byte_swap<i32>(-2)== -16777217);
    assert(byte_swap<usize>(1)==72057594037927936);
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
