# Generic hardware programming in Fairy C 2.8

The [example](../../examples/hardware_generic) uses language 22. From a copy,
try both Linux backends and the RV64 cross compiler.

```sh
fairyc lock
fairyc check --locked --cache
fairyc build --backend c --release
./build/hardware-generic
fairyc build --backend native --release --cache
./build/hardware-generic
fairyc build --backend native --target riscv64-linux-gnu --release
qemu-riscv64 -cpu rv64,v=false build/riscv64-linux-gnu/hardware-generic
```

## Concrete dimensions

An exported mixed template can be used through a same-package module alias.
For example, `cells.Buffer[i32, WIDTH]` and `cells.Buffer[i32, 2]` request
one definition if WIDTH is a local usize constant equal to two. The provider
owns the generated declaration and its source spans. An imported record
argument must be exported by that provider and qualified with its alias.
Local templates also accept local plain records. Each resulting field or
array must still be valid under the ordinary storage rules.

Use positive dimensions through 4096. The dimension evaluator supports
decimal literals, local usize constants and checked unsigned integer
arithmetic. A template argument beginning with an identifier can use a bare
constant or start arithmetic with +, - or *. Calls to const functions are
outside this evaluator. Expansion permits 256 distinct generated names per
module, at most 200 bytes per name, 32 levels of dimension evaluation and
the generic plan's expansion depth limit. Type-only declarations still use
the existing generic analysis. Mixed templates expand before type checking.

## Vector values

```fy
a: vec[8, f32] = simd.splat(2.0)
b: vec[8, f32] = simd.splat(3.0)
c := a * b + a
mask := simd.greater(c, b)
assert(simd.reduce_add(simd.select(mask, c, b)) == 64.0)
```

The supported shapes are in the [lane table](0023-hardware-model.md). The two
operands of +, - or * must have the same vector type. Integer lanes wrap.
Floating operations round at each lane operation with no implicit fused
multiply-add. Ordered equal and greater comparisons produce all-one or
all-zero bit masks. NaNs compare false and signed zeros compare equal.
Selection blends bits. Reduction adds from lane zero in increasing order.
The NaN payload is unspecified. Extracting outside the vector returns zero.
Language 22 also permits comparisons of matching f32, f64 or u64 scalars.
The language 21 transport restrictions remain in force.

## Dispatch

Use `unsafe { simd.scale_f32(p, count, factor) }` on a writable f32 pointer.
The caller must provide count live, aligned elements, with no conflicting
access. A zero count does no work. Nonempty null or misaligned inputs abort.
The shared Linux helper handles whole AVX2 blocks and scalar tails on x86,
uses the actual RVV vector length on supported RV64 GCC builds, and has an
AArch64 NEON implementation. Unsupported features use the baseline path.
The hardware vector length never becomes part of a record or foreign ABI.

For Linux LLVM builds the driver links a small C support unit when the
program needs a feature query or scale operation. Standalone emitted IR
references that helper. The compiler restricts calls to specialized routines
to the corresponding positive CPU guard. The LLVM functions are marked
noinline with target-specific features on matching architectures.

## Atomic storage

```fy
var counter := atomic.new(0)
assert(atomic.fetch_add(edit counter, 1, relaxed) == 0)
assert(atomic.load(view counter, acquire) == 1)
```

A mutable local defaults to u32. An explicit u64 or usize annotation chooses
the width. Use view for loads and edit for updates. Direct reads, assignments
and borrowing outside these operations are rejected. This local storage
does not expose a transferable reference or provide a thread API.

The unsafe raw API accepts named writable pointers to u32, usize, u64 or
pointer slots. Pointer slots support load, store, exchange and strong
compare-exchange only. The caller enforces lifetime and exclusive use of
atomic operations while shared. The [order table](0013-hardware.md) applies
to both forms. Atomic operations require a native backend. LLVM inspection
with --cost reports baseline lockFreeAtomicBits for naturally aligned words
on the supported 64-bit targets. This is target information, not a runtime
test of arbitrary storage.
