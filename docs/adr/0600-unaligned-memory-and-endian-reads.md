# ADR 0600 – Unaligned memory and endian reads

Fairy C v1.25.0 extends [memory intrinsics](0599-memory-intrinsics.md).
The admitted scalar types are `u8`, `i32`, `u32`, `i64` and `usize`.

## Native unaligned access

- `read_unaligned<T>(p) -> T` reads from `ptr u8` or `ptr mut u8`.
- `write_unaligned<T>(p, value) -> void` writes a T through `ptr mut u8`.

Both require an explicit scalar argument and unsafe scope. They copy the
native representation with fixed-size C `memcpy` between byte storage and
a typed local. The pointer is evaluated once before the write value. No
aligned T pointer is formed. These operations are neither atomic nor
volatile and do not convert byte order.

The checker rejects known nulls, insufficient known ranges, conflicting
safe loans and known non-integer local storage. A dynamic null aborts.
The caller must ensure live storage and permission for the full scalar
width. A byte pointer cannot establish allocation size or lifetime.

## Safe operations

`byte_swap(value)` reverses the bytes of an integer, preserving width,
signedness and all bits. `byte_swap<T>(value)` explicitly selects the type.
Swapping a single byte is the identity.

`bytes::read_u32_le(data, offset)` and `bytes::read_u32_be(data, offset)`
accept a shared or mutable byte slice and a `usize` offset. They return
`Result<u32, usize>` with either the decoded number or the requested
offset. They check the offset before subtracting it from the length,
including at maximum `usize`. Neither operation relies on host endianness.
The interpreter supports these reads and byte swaps.

The compiler recognizes the `bytes` namespace without an import and
also recognizes aliases of `std::bytes`. User declarations and unrelated
imported modules take precedence. These are compiler builtins, so the
frozen SDK 2.0.0 source digest and exports are unchanged.

```c
module main;
import std::bytes as bytes;

fn Result<u32, usize> decode(ref u8[] data) {
    let u32 value = bytes::read_u32_le(data, 1)?;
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
    assert(switch (bytes::read_u32_be(buf, 3)) {
        case .ok(_): { false }
        case .err(offset): { offset == 3 }
    });
    return 0;
}
```

## Compatibility

Only programs using these new operations require
`fairyc-mir-unaligned/1`. The verifier validates argument types, selected
scalar width, result type and required unsafe evidence. Existing SDK,
language revision, lock and ABI versions remain unchanged. To roll back,
replace new calls and rebuild from source using v1.24.
