package cli

import (
	"os"
	"testing"
)

func TestAllocatorMemoryPipeline(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
import std::allocator as alloc;
import std::bytes as bin;

@ffi_unchecked unsafe extern C fn ptr mut void hooks();
unsafe extern C fn i32 observe();

fn void transform(ref mut u8[] data) {
    unsafe {
        let base = data as ptr mut u8;
        let opaque = ptr_cast<void>(base);
        let ptr mut u8 start = ptr_from_addr<u8>(ptr_to_addr(ptr_cast<u8>(opaque)));
        let payload = ptr_offset(start, 1);
        assert(ptr_distance(payload, base) == 1);
        volatile_write<u8>(start, 0xa5);
        mmio::write_u8(ptr_offset(start, 17), 0x5a);
        mem_zero(payload, 16);
        write_unaligned<u32>(payload, 0x01020304);
        let lanes = simd::load_unaligned_u32x4(payload);
        simd::store_unaligned_u32x4(payload, simd::add(lanes, simd::splat_u32x4(1)));
        var u32 word = read_unaligned<u32>(payload);
        assert(word == 0x01020305);
        asm {target x86_64; instruction "bswap {word}"; inout reg word;}
        write_unaligned<u32>(payload, word);
        compiler_barrier();
        assert(volatile_read<u8>(base) == 0xa5 && base[17] == 0x5a);
    }
    assert(switch(bin::read_u32_be(data, 1)) {
        case .ok(n): {n == 0x01020305}
        case .err(_): {false}
    });
}

fn Result<i32,u32> run(bool fail) {
    let owner = unsafe {alloc::custom(hooks())}?;
    var buffer = alloc::create_in(ref owner, 18)?;
    transform(alloc::view_mut(ref mut buffer));
    if (fail) {
        let extra = alloc::create_in(ref owner, 1)?;
    }
    return .ok(42);
}

fn i32 main() {
    assert(switch(run(false)) {case .ok(n): {n == 42} case .err(_): {false}});
    assert(switch(run(true)) {case .ok(_): {false} case .err(code): {code == 1}});
    return unsafe {observe()};
}`)
	header, err := os.ReadFile("../cstdlib/allocator_v1.h")
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/hooks.c"]}`)
	writeWorkspaceFile(t, root, "native/hooks.c", string(header)+`
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

static _Alignas(16) uint8_t storage[18];
static unsigned live, rejected, released, destroyed;
static void *resize(void *ctx, void *ptr, size_t old, size_t n, size_t align) {
    (void)ctx;
    if (align != 1) abort();
    if (n == 0) {
        static const uint8_t expected[18] = {
            0xa5, 1,2,3,5, 1,0,0,0, 1,0,0,0, 1,0,0,0, 0x5a
        };
        if (!live || ptr != storage || old != sizeof storage ||
            memcmp(storage, expected, sizeof storage) != 0) abort();
        live = 0;
        ++released;
        return NULL;
    }
    if (ptr || old) abort();
    if (live) {
        if (n != 1 || destroyed != 1) abort();
        ++rejected;
        return NULL;
    }
    if (n != sizeof storage || released != destroyed) abort();
    live = 1;
    return storage;
}
static void destroy(void *ctx) {
    (void)ctx;
    if (live || released != destroyed + 1) abort();
    ++destroyed;
}
static struct fy_allocator_hooks_v1 table = {NULL, resize, destroy};
void *hooks(void) { return &table; }
int32_t observe(void) {
    return released == 2 && destroyed == 2 && rejected == 1 && !live ? 42 : 1;
}
`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}
