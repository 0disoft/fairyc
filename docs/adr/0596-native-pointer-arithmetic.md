# ADR 0596 – Native pointer arithmetic

Fairy C v1.21.0 extends [native integer access](0595-unsafe-raw-integer-access.md)
with three builtins and indexing. All four forms require an unsafe block
or unsafe function. Existing user declarations take precedence over the
unqualified builtin names. No new keyword, ABI, SDK or lock revision is needed.

## Operations

Let P be `ptr T` or `ptr mut T` with T in `u8`, `i32`, `u32`, `i64`, `usize`.

| Expression | Result | Contract |
|---|---|---|
| `ptr_offset(p, n)` | P | Advance by n elements of T. |
| `ptr_byte_offset(p, n)` | `ptr u8` or `ptr mut u8` | Advance by n bytes, preserving write permission. |
| `ptr_distance(a, b)` | `i64` | Compute a minus b in elements. Both operands must have the same pointer type. |
| `p[i]` | T | Read or assign a named pointer's element at a `usize` index. |

An offset accepts `i64` or `usize`. Literal offsets default to `i64`.
Use negative signed offsets to move back. No other implicit integer
conversion is added. A byte offset produces a byte pointer even for zero.
Index assignment requires `ptr mut T`. The base and index are evaluated
once, in order, before the right-hand side. Compound stores also snapshot
the old element before evaluating the right-hand side. Array and slice
indexing retain their existing bounds checks.

```c
module main;

fn i32 main() {
    unsafe {
        let ptr u8 start = b"ABCD" as ptr u8;
        let end = ptr_offset(start, 4);
        let last = ptr_offset(end, -1);
        assert(ptr_distance(last, start) == 3);
        assert(last[0] == 68);

        var i32 value = 40;
        let p = ref mut value as ptr mut i32;
        p[0] += 2;
        assert(*p == 42);
        let bytes = ptr_byte_offset(p, 0);
        assert(ptr_distance(ptr_byte_offset(p, 4), bytes) == 4);
    }
    return 0;
}
```

## Validity

The caller must supply non-null, live pointers into the same array object
for subtraction. A single scalar counts as a one-element array. The
difference must fit the target's signed pointer difference type. Every
intermediate pointer must remain within the allocation or exactly one past
its end. Never dereference the end pointer. Byte addressing must stay
within the applicable object representation. All reads and writes must
respect the storage's permissions, alignment, initialization and aliasing.

Direct scalar addresses and byte literals carry static extents. The checker
rejects known null pointers, provably unrelated roots and literal offsets
outside those extents. Copies and offsets propagate known local roots for
loan conflict checking. Unknown distances, external buffers and arbitrary
aliases require the caller to establish validity. There are no dynamic
bounds checks on raw pointers. Invalid operations can cause undefined behavior.

## Lowering

Indexing uses a typed element offset followed by the existing raw load
or store. The three MIR operations carry operand types, units, source span
and unsafe scope. The verifier checks them again on cache decode. Artifacts
containing any of them use `fairyc-mir-pointer-arithmetic/1`. Older raw
loads and stores alone retain their v1.20 artifact version.

The native backend uses typed C pointer addition, a byte pointer conversion
for byte offsets and pointer subtraction for distance. The interpreter and
the restricted contract profile continue to exclude raw addresses.
