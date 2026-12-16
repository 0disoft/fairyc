# CPU features and fixed vectors (2.15)

The [wide vector example](../../examples/hardware_wide/src/main.fy) doubles
64 bytes with a guarded AVX-512BW implementation and a baseline fallback.
From a copy of the example on Linux AMD64, use the following commands.

```sh
fairyc capabilities --target x86_64-linux-gnu --json
fairyc check --backend native
fairyc emit --ir
fairyc build --backend native --release --cache
./build/hardware-wide
```

The example exits with 42 after checking all five 512-bit shapes. The C
backend accepts the same source with `fairyc build --backend c --release`.

## Fixed widths

Language 22 accepts these lane counts in `vec[count, element]`.

| Element | 128 bits | 256 bits | 512 bits |
| --- | ---: | ---: | ---: |
| u8 | 16 | 32 | 64 |
| i32, u32, f32 | 4 | 8 | 16 |
| f64 | 2 | 4 | 8 |

These are logical widths. The compiler may split a vector into narrower
operations or scalar lanes. Language 21 retains its original three integer
shapes. Variable-length vectors are reserved for future work.

The [existing lane rules](0018-generic-hardware.md#vector-values) apply.
Comparison masks have the original lane count and element width. Raw loads
and stores require the entire width to be live, with alignment equal to
the width in bytes for aligned operations. Unaligned operations relax only
alignment. For example, `simd.store_unaligned_u8x64` requires 64 writable
bytes in an unsafe scope. Vector values do not extend a pointer's lifetime.
The private LLVM calling convention passes vectors wider than 128 bits by
address so baseline and specialized functions agree on argument and return
storage. This convention is internal and is not an external vector ABI.

## Dispatch

| Linux target | Queries for this architecture | Private function specializations |
| --- | --- | --- |
| x86-64 | sse2, avx2, fma, avx512f, avx512bw, avx512dq, avx512vl, avx512vnni | All listed except sse2 |
| AArch64 (C) | neon, dotprod, sve, sve2 | neon, dotprod |
| RV64 | rvv | rvv |

`cpu.has` tests an individual capability. The [fma specialization](0026-avx2.md) requires AVX2 and FMA. The AVX-512 subsets require F,
SVE2 requires SVE, and RVV retains the GCC 15 toolchain gate. AArch64
queries use the Linux capability words when header definitions are present.
Foreign features and interpreter queries return false. The build host does
not decide the result. A true query permits a direct call to a matching
`@cpu` function only in the positive arm. The attribute permits instruction
selection within that function and does not force a particular instruction.
Probing SVE does not enable SVE vector types and does not change fixed widths.

The hardware contract revision participates in LLVM unit and final cache
keys. A change to a query or a specialized function invalidates the affected
code. Runtime CPU feature values are not baked into cached images.

For rollback to 2.14, keep the source and lock together. Replace new queries,
specializations and 512-bit values with supported earlier forms before
rebuilding with that compiler. No manifest or source language revision changed.
