# ADR 0597 – Native pointer addresses

Fairy C v1.22.0 adds three unsafe operations for the integer pointers in
[ADR 0596](0596-native-pointer-arithmetic.md). Each requires an unsafe
block or unsafe function. Existing declarations take precedence.

| Expression | Result | Contract |
|---|---|---|
| `ptr_to_addr(p)` | `usize` | Expose the native address. Null maps to zero. |
| `ptr_from_addr<T>(a)` | `ptr T` by default | Restore a raw pointer from a `usize`. Zero maps to null. An explicit `ptr mut T` destination requests write access. |
| `ptr_with_addr(p, a)` | Same type as p | Move from p to address a within the same allocation, retaining the base's permissions. |

T is one of `u8`, `i32`, `u32`, `i64` or `usize`. The form
`let ptr T q = ptr_from_addr(a);` takes T from the destination.
No implicit casts, general pointer retyping or raw-to-safe references
are introduced.

```c
module main;

fn i32 main() {
    var i32 x = 40;
    unsafe {
        let ptr mut i32 p = ref mut x as ptr mut i32;
        let usize address = ptr_to_addr(p);
        let ptr mut i32 restored = ptr_from_addr<i32>(address);
        *restored += 1;
        let end = ptr_offset(p, 1);
        let back = ptr_with_addr(end, address);
        *back += 1;
        assert(ptr_to_addr(back) == address);
    }
    assert(x == 42);
    return 0;
}
```

## Safety contract

Direct address copies retain known local origins, offsets and source
permissions. The checker rejects known element changes, write upgrades,
null dereferences, one-past accesses and conflicts with live safe loans.
A numeric address does not keep storage alive or transfer ownership.
Arithmetic on integers, external calls and unknown origins can lose these
facts. The unsafe caller must ensure lifetime, alignment, valid contents,
aliasing and write permission at every access.

For `ptr_with_addr`, both addresses must be non-null element boundaries
in the same array, including its one-past position. The base is evaluated
once before the address. Generated C advances or retreats the typed base
by the unsigned address difference divided by the element size. There is
no runtime validation of these preconditions.

## Native representation

The C backend uses `uintptr_t` on supported 64-bit targets. The interpreter
does not simulate native addresses. MIR carrying these operations uses
`fairyc-mir-pointer-address/1` and requires explicit unsafe scope metadata.
Older programs keep their existing MIR versions. No SDK, lock or ABI
revision is required.
