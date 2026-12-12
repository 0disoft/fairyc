package cli

import "testing"

func TestPointerCastNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
fn i32 main(){
    var i32 x=40;
    unsafe {
        let p=ref mut x as ptr mut i32;
        let opaque=ptr_cast<void>(p);
        let bytes=ptr_cast<u8>(opaque);
        assert(ptr_to_addr(bytes)==ptr_to_addr(p));
        let q=ptr_cast<i32>(bytes);
        *q+=2;
        let ptr void v=ptr_cast(q);
        let r=ptr_cast<i32>(v);
        assert(*r==42);
        let ptr void n=null;
        let z=ptr_cast<u8>(n);
        assert(z==null);
    }
    return x;
}`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestPointerCastForeignArray(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
@ffi_unchecked unsafe extern C fn ptr mut void values();
unsafe extern C fn i32 observe();
fn i32 main(){
    unsafe {
        let p=ptr_cast<i32>(values());
        p[1]+=2;
        return observe();
    }
}
`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/array.c"]}`)
	writeWorkspaceFile(t, root, "native/array.c", `#include <stdint.h>
static int32_t data[] = {1,40,3};
void *values(void) {return data;}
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
