package cli

import "testing"

func TestPointerAddressNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
fn i32 main(){
    var i32 x=40;
    unsafe {
        let ptr i32 z=ptr_from_addr<i32>(0);
        assert(z==null);
        assert(ptr_to_addr(z)==0);
        let p=ref mut x as ptr mut i32;
        let a=ptr_to_addr(p);
        let ptr mut i32 q=ptr_from_addr<i32>(a);
        *q+=1;
        let end=ptr_offset(p,1);
        let back=ptr_with_addr(end,a);
        *back+=1;
        assert(ptr_to_addr(back)==a);
    }
    return x;
}`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestPointerAddressForeignArray(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
@ffi_unchecked unsafe extern C fn ptr mut i32 values();
unsafe extern C fn usize address();
unsafe extern C fn i32 observe();
fn i32 main(){
    unsafe {
        let p=values();
        let a=address();
        let q=ptr_with_addr(p,a);
        assert(ptr_distance(q,p)==1);
        assert(ptr_to_addr(q)==a);
        *q+=1;
        let ptr mut i32 r=ptr_from_addr<i32>(a);
        *r+=1;
        return observe();
    }
}`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/array.c"]}`)
	writeWorkspaceFile(t, root, "native/array.c", `#include <stdint.h>
static int32_t data[] = {1,40,3};
int32_t *values(void) {return data;}
uintptr_t address(void) {return (uintptr_t)&data[1];}
int32_t observe(void) {return data[0]==1 && data[2]==3 ? data[1] : 0;}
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
