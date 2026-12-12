package cli

import "testing"

func TestMemoryIntrinsicNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;

fn i32 main() {
    var u8[5] data = [0,0,0,0,0];
    let ref mut u8[] dst = ref mut data;
    mem::fill(dst, 9);
    let count = mem::copy(dst, b"ABCD");
    assert(count == 4 && dst[4] == 9);
    unsafe {
        let p = dst as ptr mut u8;
        let src = b"ABCD" as ptr u8;
        mem_zero(p, 5);
        mem_copy(p, src, 4);
        mem_move(ptr_offset(p, 1), p, 4);
        mem_set(p, 42, 1);
        assert(mem_compare(ptr_offset(p, 1), src, 4) == 0);
    }
    assert(dst[0] == 42 && dst[4] == 68);
    assert(mem::copy(dst,b"123456")==5);
    assert(dst[4]==53);
    assert(mem::copy(dst,b"")==0);
    unsafe {
        let ptr mut u8 z=null;
        mem_zero(z,0);
        mem_set(z,255,0);
        mem_move(z,z,0);
        mem_copy(z,z,0);
        assert(mem_compare(z,z,0)==0);
        let a=b"A" as ptr u8;
        let b=b"B" as ptr u8;
        assert(mem_compare(a,b,1)== -1);
        assert(mem_compare(b,a,1)==1);
        var i32 x=3;
        var i32 y=42;
        var ptr mut i32 q=ref mut x as ptr mut i32;
        let r=ref mut y as ptr mut i32;
        mem_copy(q,r,{q=r;4});
        assert(x==42);
        mem_zero(q,4);
        assert(y==0);
    }
    return 42;
}
`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}
