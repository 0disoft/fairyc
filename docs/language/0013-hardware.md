# Hardware parallelism in Fairy C 2.3

Use the [hardware example](../../examples/hardware) with language 22 and
the Linux C11 backend. In a copy of the directory run `fairyc prepare --all`,
`fairyc test --native --release` and, with the cross toolchain installed,
`fairyc test --target riscv64-linux-gnu --runner qemu --release`.
The worker fixture uses the native allocator. For interpreter parity, copy only
`tests/main.fy` into the test directory and run `fairyc test --exact tests::main::vectors`.

See [generic hardware programming](0018-generic-hardware.md) for the language 22 additions.

## Vectors

See [the 2.15 hardware model](0023-hardware-model.md) for the extended
512-bit lane table, feature queries and specialization rules.

| Element | 128 bits | 256 bits |
| --- | --- | --- |
| u8 | vec[16, u8] | vec[32, u8] |
| i32 | vec[4, i32] | vec[8, i32] |
| u32 | vec[4, u32] | vec[8, u32] |
| f32 | vec[4, f32] | vec[8, f32] |
| f64 | vec[2, f64] | vec[4, f64] |

The integer [lane rules](../adr/0603-simd-intrinsics.md) apply to both widths.
For example, `simd.splat_u32x8(13)` produces eight lanes. The new
`simd.mul(a, b)` wraps each product to the lane width. Explicit load and
store names use the same suffix. A 256-bit access requires 32 live bytes
and 32-byte alignment unless explicitly unaligned. Wide lane loops permit
compiler vectorization without requiring AVX2 throughout the binary.

`simd.sum(data)` sums a view of bytes modulo the width of usize. A single
binary includes a portable implementation and a target-specific implementation
on supported toolchains. AVX2 handles 32 bytes at a time and a scalar tail.
RVV uses the actual vector length at each step with at most 256 bytes per
16-bit widening reduction. Vector registers stay local to the kernel.

## Feature selection

```fy
@cpu(avx2)
fast(data: view []u8) -> usize {
    return simd.sum(data)
}

sum(data: view []u8) -> usize {
    if cpu.has(avx2) {
        return fast(data)
    }
    return simd.sum(data)
}
```

The condition must be a direct positive test for the matching feature.
The true arm admits direct calls to that variant. Use a private, safe,
nongeneric free function with a single attribute, either @cpu(avx2) or
@cpu(rvv). Specialized functions are compiled out of line. Keep ordinary
code at the baseline ISA. The compiler also accepts cpu.has(sse2) on x86-64
and cpu.has(neon) on AArch64 as baseline queries. Foreign features report
false. The interpreter selects portable code. The static
[when predicate](0012-compile-time.md) still describes only target baselines.

AVX2 dispatch uses compiler CPU detection. Linux RV64 uses the V capability
from AT_HWCAP with GCC 15 or newer. Earlier toolchains select scalar code.
A baseline binary also needs baseline-compatible startup objects, libc and
libgcc. Check the same static executable under QEMU with `-cpu rv64,v=false`
and `-cpu rv64,v=true,vlen=128` before claiming portability.

## Atomic operations

The following table uses an aligned, live, writable `*u32` in unsafe code. The caller must ensure
all concurrent accesses are atomic, keep storage live and avoid conflicting
borrows. These operations do not transfer ownership or make raw pointers
shareable in safe code. Null or misaligned addresses trap at runtime.

| Call under atomic | Result | Permitted orders |
| --- | --- | --- |
| load(p, order) | u32 | relaxed, acquire, seq_cst |
| store(p, value, order) | void | relaxed, release, seq_cst |
| exchange, fetch_add, fetch_sub, fetch_and, fetch_or, fetch_xor with (p, value, order) | previous u32 | all five |
| compare_exchange(p, expected, desired, success, failure) | bool, strong comparison | success allows all five |
| fence(order) | void | acquire, release, acq_rel, seq_cst |

The five orders are relaxed, acquire, release, acq_rel and seq_cst.
Failure allows relaxed for all success orders, acquire for acquire, acq_rel
or seq_cst success, and seq_cst only for seq_cst success. Orders are names
checked in the frontend and again in MIR. Native execution is required.

## Scoped sharing and cache hints

`thread.sum(data)` accepts only a shared byte view and returns the same sum.
On Linux inputs of at least 65536 bytes are split into two read-only spans.
One worker runs alongside the caller and joins before the borrow ends.
Smaller inputs, thread creation failure and interpreter execution use a
single path. Worker startup cost can outweigh parallelism. There is no
general spawn, detached task, resource transfer or shared mutable handle API.

`cpu.cache_line()` reports the L1 data cache line size in bytes or zero if
unknown. `cpu.prefetch(data, index)` hints a read only for an in-bounds index.
`cpu.aligned(data, alignment)` tests a nonempty byte view against a positive
power of two. It never changes the alignment guarantee of a pointer. The
interpreter uses zero, a no-op and false respectively.

The compiler-private artifact version for the new instructions and CPU
function metadata is `fairyc-mir-hardware/1`. Rebuild cached artifacts with
the matching compiler. Existing projects can retain the language 21 frontend.
