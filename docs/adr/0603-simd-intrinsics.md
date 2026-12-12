# ADR 0603 – SIMD intrinsics

Fairy C v1.28.0 introduces three 128-bit value types. Each has a fixed
lane count and a single integer element type. They are available to
ordinary Fairy functions. No foreign vector ABI is specified.

| Vector | Element | Lanes | Splat |
|---|---|---|---|
| `u8x16` | `u8` | 16 | `simd::splat_u8x16(255)` |
| `i32x4` | `i32` | 4 | `simd::splat_i32x4(-1)` |
| `u32x4` | `u32` | 4 | `simd::splat_u32x4(1)` |

## Safe operations

The compiler recognizes the `simd` namespace when no module is imported
under that name. `simd::splat(x)` infers the vector from x. All other
vector operands of one operation must have identical types. The
interpreter and native backend implement the same lane rules.

| Operation under `simd::` | Result |
|---|---|
| `add(a,b)`, `sub(a,b)` | Wrap per lane modulo 2 to the lane width. Ordinary scalar arithmetic keeps its existing checks. |
| `and(a,b)`, `or(a,b)`, `xor(a,b)` | Bitwise operation. |
| `equal(a,b)`, `greater(a,b)` | All bits set for true, zero for false. Greater uses the lane signedness. |
| `select(mask,a,b)` | Bitwise blend, selecting bits of a where mask is one and b elsewhere. |
| `shuffle(a,indices)` | Each lane selects one lane from a by unsigned index. Invalid indices produce zero. |
| `extract(a,index)` | Scalar at a zero-based `usize` index, or zero when outside the vector. |

## Native memory

Replace V with the vector name, for example `simd::load_u32x4(p)`.
All memory operations require unsafe scope. `load_V(p)` and
`store_V(p,v)` require a 16-byte aligned pointer to the lane type.
`load_unaligned_V(p)` and `store_unaligned_V(p,v)` permit arbitrary byte
alignment through a byte pointer and also accept valid lane pointers.
Stores require write permission. Arguments evaluate once from left to
right. Each operation copies exactly 16 bytes in native order. Alignment
and null failures abort before the copy. The compiler rejects known
short ranges, known nulls and conflicts with tracked safe loans. The
caller ensures storage lifetime and sufficient size for unknown ranges.
These are ordinary memory transfers without volatile or atomic semantics.

```c
module main;

fn u32x4 add_one(u32x4 input) {
    return simd::add(input, simd::splat_u32x4(1));
}

fn i32 main() {
    var u8[18] bytes = [0; 18];
    let ref mut u8[] data = ref mut bytes;
    unsafe {
        let p = ptr_offset(data as ptr mut u8, 1);
        write_unaligned<u32>(p, 41);
        let u32x4 a = simd::load_unaligned_u32x4(p);
        let result = add_one(a);
        simd::store_unaligned_u32x4(p, result);
        assert(read_unaligned<u32>(p) == 42);
        assert(simd::extract(result, 3) == 1);
    }
    assert(data[0] == 0 && data[17] == 0);
    return 0;
}
```

## Code generation and compatibility

The C11 backend copies through a private 16-byte representation. It
selects SSE2 for arithmetic, logic, comparison and blend when enabled by
the target compiler. Unsigned comparisons bias the sign bit. The byte
shuffle uses a 128-bit shuffle intrinsic when the translation unit enables
AVX2. Other shuffles use lane selection. Portable scalar code covers
targets without SSE2. Selection happens at compilation. The default build
does not request AVX2. A manually targeted build requires a compatible CPU.
The Linux partition cache already keys on toolchain, target, flags,
source and preprocessor context.

SIMD operations require `fairyc-mir-simd/1`. The existing memory verifier
checks lane and operand types, destinations and unsafe evidence. No SDK,
runtime ABI or lock change is required. To return to v1.27, replace the
vector types and operations with scalar equivalents and rebuild.
