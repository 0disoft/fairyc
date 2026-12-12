package cli

import "testing"

func TestRawAccessNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
unsafe fn i32 update(ptr mut i32 p) {
    *p += 1;
    return *p;
}
fn i32 main(){
    var i32 x=39;
    var i32 y=0;
    var u8 b=1;
    var i64 wide=2;
    var u32 word=3;
    var usize count=4;
    unsafe {
        var ptr mut i32 p=ref mut x as ptr mut i32;
        *p = *p + 1;
        assert(update(p)==41);
        *p = {p=ref mut y as ptr mut i32; 42};
        *p = 7;
        let ptr i32 q=ref x as ptr i32;
        assert(*q==42);
        let ptr mut u8 pb=ref mut b as ptr mut u8;
        let ptr mut i64 pw=ref mut wide as ptr mut i64;
        let ptr mut u32 pu=ref mut word as ptr mut u32;
        let ptr mut usize pc=ref mut count as ptr mut usize;
        *pb=255; *pw=200; *pu=9; *pc=10;
        assert(*pb==255);assert(*pw==200);assert(*pu==9);assert(*pc==10);
        let ptr u8 first=b"ABC" as ptr u8;
        assert(*first==65);
    }
    assert(y==7);
    return x;
}`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestRawAccessForeignStorage(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
@ffi_unchecked unsafe extern C fn ptr mut i32 counter();
unsafe extern C fn i32 observe();
fn i32 main() {
    unsafe {
        let ptr mut i32 p = counter();
        if (p == null) {return 1;};
        *p = *p + 2;
        return observe();
    }
}`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/counter.c"]}`)
	writeWorkspaceFile(t, root, "native/counter.c", `#include <stdint.h>
static int32_t value = 40;
int32_t *counter(void) { return &value; }
int32_t observe(void) { return value; }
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
