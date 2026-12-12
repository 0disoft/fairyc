# ADR 0598 – Native pointer casts

Fairy C v1.23.0 adds `ptr_cast<T>(p)` in unsafe blocks and unsafe
functions. It evaluates p once and changes the pointee type at the same
address. The result preserves null and write permission. An expected
read-only pointer type can discard write permission. An explicit
destination can supply the element type, as in `let ptr u8 q = ptr_cast(p);`.
User functions and templates retain precedence.

Both pointers must have an element in `u8`, `i32`, `u32`, `i64`, `usize`,
or `void`. A void pointer can transport an opaque C address. It cannot
be dereferenced. The operation neither creates a safe reference nor
changes the rules for `as` or [numeric addresses](0597-native-pointer-addresses.md).

```c
module main;

fn i32 main() {
    var i32 value = 40;
    unsafe {
        let p = ref mut value as ptr mut i32;
        let opaque = ptr_cast<void>(p);
        let bytes = ptr_cast<u8>(opaque);
        assert(ptr_to_addr(bytes) == ptr_to_addr(p));
        let restored = ptr_cast<i32>(bytes);
        *restored += 2;
    }
    assert(value == 42);
    return 0;
}
```

## Access contract

The cast preserves tracked owners, byte positions and allocation sizes.
The checker rejects a provably misaligned displacement from a suitably
aligned integer local. A load or store with a known position must fit
in full, including indexed access. Existing live safe loans still apply.

The caller must ensure that the address is correctly aligned at conversion
and that every access respects the object's lifetime, extent, permissions
and C effective type and aliasing rules. A byte view can inspect an object
representation. A cast alone cannot make arbitrary bytes a valid object
of the destination type. There are no dynamic alignment or bounds checks.

## Compatibility

The native backend emits a direct C pointer cast without an integer
intermediate. The interpreter does not execute native casts. Programs
using the operation require `fairyc-mir-pointer-cast/1` with verified
unsafe scope and pointer types. Other programs keep their existing
artifact versions. To return to v1.22, remove the new calls and rebuild
from source. No ABI, SDK or lock revision is required.
