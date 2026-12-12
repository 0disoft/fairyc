package cli

import (
	"strings"
	"testing"
)

func TestVolatileNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;

fn i32 main() {
    var u32 reg = 0;
    unsafe {
        let p = ref mut reg as ptr mut u32;
        volatile_write<u32>(p, 17);
        mmio::write_u32(p, 42);
        compiler_barrier();
        let u32 first = volatile_read<u32>(p);
        let u32 second = mmio::read_u32(p);
        assert(first == 42 && second == 42);
    }
    var u8 byte=0;
    var i64 wide=0;
    var usize word=0;
    unsafe {
        let b=ref mut byte as ptr mut u8;
        mmio::write_u8(b,255);
        assert(mmio::read_u8(b)==255);
        let p=ref mut wide as ptr mut i64;
        volatile_write<i64>(p,-123);
        assert(volatile_read<i64>(p)== -123);
        let q=ref mut word as ptr mut usize;
        volatile_write<usize>(q,17);
        assert(volatile_read<usize>(q)==17);
        var u32 other=0;
        var ptr mut u32 dest=ref mut reg as ptr mut u32;
        volatile_write<u32>(dest,{dest=ref mut other as ptr mut u32;7});
        assert(reg==7 && other==0);
    }
    return 42;
}
`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestMMIOMockRegister(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
@ffi_unchecked unsafe extern C fn ptr mut u32 mock_register();
unsafe extern C fn i32 observe();
fn i32 main() {
    unsafe {
        let p = mock_register();
        volatile_write<u32>(p, 17);
        mmio::write_u32(p, 42);
        compiler_barrier();
        discard volatile_read<u32>(p);
        discard mmio::read_u32(p);
        return observe();
    }
}
`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/register.c"]}`)
	writeWorkspaceFile(t, root, "native/register.c", `#include <stdint.h>
static uint32_t reg;
uint32_t *mock_register(void) { return &reg; }
int32_t observe(void) { return reg == 42 ? 42 : 1; }
`)
	if code, out, diag := runForTest([]string{"prepare", "--all"}, root); code != 0 || diag != "" {
		t.Fatalf("prepare %d %s %s", code, out, diag)
	}
	code, unit, diag := runForTest([]string{"experimental", "emit-workspace-c", "--target", "x86_64-linux-gnu", "--locked"}, root)
	if code != 0 || diag != "" {
		t.Fatalf("emission %d %s", code, diag)
	}
	store, load, fence := "*(volatile uint32_t *)", "*(const volatile uint32_t *)", "atomic_signal_fence(memory_order_seq_cst)"
	if strings.Count(unit, store) != 2 || strings.Count(unit, load) != 2 || strings.Count(unit, fence) != 1 ||
		strings.LastIndex(unit, store) >= strings.Index(unit, fence) || strings.Index(unit, load) <= strings.Index(unit, fence) {
		t.Fatalf("unexpected register accesses: %s", unit)
	}
	for _, args := range [][]string{{"run", "--locked"}, {"run", "--release", "--locked"}} {
		if code, out, diag := runForTest(args, root); code != 42 || diag != "" {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
}
