# ADR 0599 – Memory intrinsics

Fairy C v1.24.0 adds byte operations on borrowed slices and native raw
integer pointers. Existing declarations take precedence. An imported
module named `mem` retains its own namespace.

## Borrowed byte slices

- `mem::copy(dst, src) -> usize` copies the shorter of the two lengths
  and returns the number of bytes copied. Any remaining destination
  bytes are unchanged. The source is a shared or mutable byte slice.
- `mem::fill(dst, byte) -> void` fills the entire destination with a `u8`.

Both require a `ref mut u8[]` destination. Normal loan and alias checks
apply. Neither retains a reference. The interpreter charges a step for
each byte. Native code uses `memmove` and `memset`.

## Unsafe native operations

The count is a `usize` in bytes. Pointer arguments use the integer
pointees in [ADR 0595](0595-unsafe-raw-integer-access.md). A destination
must be mutable. Neither arbitrary resources nor safe references are
accepted as raw arguments. Inputs are evaluated once in source order.

| Operation | Native semantics |
|---|---|
| `mem_copy(dst, src, n)` | Copy disjoint ranges using `memcpy`. |
| `mem_move(dst, src, n)` | Copy with overlap allowed using `memmove`. |
| `mem_set(dst, byte, n)` | Repeat one `u8` using `memset`. |
| `mem_zero(dst, n)` | Fill with zero bytes. No typed initialization or secure erasure guarantee. |
| `mem_compare(a, b, n)` | Compare unsigned bytes lexicographically using `memcmp` and return `i32` of -1, 0 or 1. |

Only comparison returns a value. Zero length skips all memory accesses,
allows typed null pointers and yields equality for comparison. The
checker rejects known nonempty null ranges, constant lengths exceeding
known remaining storage, provable copy overlap and known loan conflicts.
For nonzero counts the native code aborts on null or overlapping
`mem_copy` ranges before calling libc. Overlap checks use the flat
native address space of supported targets.

The caller must guarantee live, sufficiently large ranges, readable
source bytes and writable destination bytes. Do not use erased addresses
to duplicate ownership, forge references or invalidate object representations.
There is no general runtime check for allocation size or lifetime.

```c
module main;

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
    return 0;
}
```

## Compatibility

Memory operations use verified `fairyc-mir-memory/1` artifacts. Raw forms
require matching unsafe evidence. Other programs retain their previous
artifact versions. No SDK, ABI or lock revision is required. To roll back,
replace intrinsic calls and rebuild from source with v1.23.
