package cli

import "testing"

func TestPointerArithmeticNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
fn i32 main(){
    var i32 x=11;
    var i32 y=25;
    var usize evaluations=0;
    unsafe {
        var ptr mut i32 p=ref mut x as ptr mut i32;
        let q=ptr_offset(p,{p=ref mut y as ptr mut i32;0});
        let usize zero=0;
        let end=ptr_offset(q,1);
        let back=ptr_offset(end,-1);
        assert(ptr_distance(q,end)== -1);
        assert(ptr_distance(end,back)==1);
        back[zero]+=1;
        assert(q[0]==12);
        p[{evaluations+=1;p=q;zero}]+={evaluations+=1;5};
        assert(p[0]==12);
        let bytes=ptr_byte_offset(q,0);
        bytes[0]=42;
        let text=b"abcdef" as ptr u8;
        let suffix=ptr_offset(text,2);
        assert(suffix[1]==100);
        assert(ptr_distance(suffix,text)==2);
    }
    assert(evaluations==2);
    assert(y==30);
    return x;
}`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestPointerArithmeticForeignArray(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
@ffi_unchecked unsafe extern C fn ptr mut i32 values();
unsafe extern C fn i32 observe();
fn i32 main(){
    unsafe {
        let p=values();
        if(p==null){return 1;};
        let usize n=3;
        let end=ptr_offset(p,n);
        let last=ptr_offset(end,-1);
        assert(ptr_distance(end,p)==3);
        assert(ptr_distance(p,last)== -2);
        assert(*last==40);
        p[2]+=2;
        let q=ptr_offset(p,1);
        q[0]=13;
        let bytes=ptr_byte_offset(q,1);
        assert(bytes[0]==0);
        assert(ptr_distance(bytes,ptr_byte_offset(q,0))==1);
        return observe();
    }
}`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/array.c"]}`)
	writeWorkspaceFile(t, root, "native/array.c", `#include <stdint.h>
static int32_t data[] = {1,2,40};
int32_t *values(void) {return data;}
int32_t observe(void) {return data[0]==1 && data[1]==13 ? data[2] : 0;}
`)
	for _, args := range [][]string{{"prepare", "--all"}, {"run", "--locked"}, {"run", "--release", "--locked"}} {
		want := 42
		if args[0] == "prepare" {
			want = 0
		}
		if code, out, diag := runForTest(args, root); code != want || diag != "" {
			t.Fatalf("%v: %d %q %q", args, code, out, diag)
		}
	}
}
