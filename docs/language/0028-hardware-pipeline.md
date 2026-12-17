# Linux hardware pipeline (language 22)

## 2.20 — AArch64 native preview

Use `build --backend native --target aarch64-linux-gnu --release` with
Clang and aarch64-linux-gnu-gcc on Linux. Run the static image under
`build/aarch64-linux-gnu/` with qemu-aarch64. Set FAIRYC_ARM64=1 to
exercise cross execution in the CLI tests. The existing AAPCS64 classifier
limits C record boundaries to flat integer records up to 16 bytes.
Scalar floating point uses LLVM's target convention. Host CPU tuning is
unavailable on cross builds. Assembly inspection reports ARM registers.

## 2.21 — NEON byte vectors

`simd.dot_u8(a,b)` widens sixteen unsigned byte products and sums them
into u32. AArch64 supports `@cpu(neon)` and guarded `@cpu(dotprod)`.
The latter permits UDOT. Byte shuffle uses TBL with zero for invalid
indices. The existing integer, saturating and floating vector operations
remain available. These specializations are private and require matching
positive capability guards.

## 2.22 — Scalable byte and float kernels

`simd.lanes_u8()` returns the current scalable byte lane count, or 1
on the scalar path. The interpreter reports 1. In unsafe scope,
`simd.add_sat_u8(p,n,k)` adds a u8 to n writable bytes, clamping at 255.
SVE2 predicates the final access. SVE uses the same tail policy for
`simd.scale_f32`. Scalable types remain private to these helpers, with
no public scalable vector ABI or user-declared scalable locals. See the
[131-byte example](../../examples/scalable_bytes/src/main.fy).

## 2.23 — RISC-V V

GCC 15+ helpers select V at run time. Byte kernels query the actual
e8,m1 VL for the remaining length. `simd.add_sat_even_u8(p,n,k)` applies
the saturating update to offsets 0, 2, 4 ... below the byte length n.
It uses strided vector loads and stores on V, and a scalar loop elsewhere.
The same unsafe extent and write checks apply as for the dense operation.

## 2.24 — Checked three-register assembly

Language 22 accepts AArch64 add, sub, mul, and, orr, eor and nop in
unsafe assembly. RISC-V also gains mul. Use the three-operand destination,
left, right order with named inputs and one output. Both targets support
`memory barrier` and explicit scratch clobbers x9–x11 or t0–t2 respectively.
The assembler allocates general registers. Stack, control flow, free-form
instruction blocks and implicit memory operands remain excluded.

## 2.25 — Layout analysis

`fairyc layout Name --analyze [--json]` reports top-level padding, the
stride of each field in an array of records versus a separate contiguous
column, and whether record alignment and stride guarantee isolation on
assumed 64-byte lines. This is a model, not a CPU query. A stable sort by
descending field alignment is reported only when it saves storage at the
existing record alignment. Consider that order only for a new private type.
No field is moved. JSON uses `fairyc.layout-analysis/v1`; ordinary layout
output and foreign ABI contracts are unchanged.

## 2.26 — Checked loop induction

For an unchanged, unexposed usize below another usize, the next unit
increment cannot overflow. LLVM lowering removes that check using the
existing single-predecessor bounds proof. Constant larger steps need a
sufficiently small proven bound. Calls and counter reassignments invalidate
the proof. LLVM retains control of vector width, dependence analysis and
profitability. No floating-point reassociation is enabled.

## 2.27 — Automatic CPU dispatch

Place `@cpu(auto)` on a private non-generic function. Call it directly.
Native Linux code keeps a baseline and guarded clones in one cache unit.
The first usize parameter, if present, is a size hint. The initial minimum
counts are 32 for AVX2, 1024 for AVX-512F, 64 for SVE or RVV, and 128
for SVE2. These are heuristics. Without a hint the best available feature
in that order of preference (widest first) is selected at each call.
NEON is baseline on AArch64. GCC Linux x86-64 uses target_clones with
its own resolver. Other C builds and the interpreter retain baseline behavior.
The attribute does not authorize feature-only source instructions.

## 2.28 — Instrumented builds and link-time optimization

On x86-64 Linux, these flags select the native release driver. Use a
matching Clang profile runtime, llvm-profdata and ld.lld on PATH.

```sh
fairyc build --release --pgo-generate
LLVM_PROFILE_FILE=training.profraw ./build/app
llvm-profdata merge training.profraw -o training.profdata
fairyc build --release --pgo-use training.profdata --lto thin
```

Replace app with the package name. Thin and full LTO also work without
profiles. Use a representative workload and the same source and cache
mode for both builds. Profiles are trusted local build inputs. Clang
profile mismatch warnings are promoted to errors. Regenerate the profile
or omit the PGO option to return to baseline optimization. The driver
snapshots the input, keys LLVM objects by profile digest and mode, and
bypasses the final image cache so that linking is always repeated.

## 2.29 — Newline search and reference measurements

The [benchmark](../../tools/benchmarks/native/src/main.fy) checks four
32-byte vectors per iteration. A combined mask rejects blocks without
matches. The first matching block is searched in order, followed by a
scalar tail when necessary. No load crosses the supplied byte length.
Absence returns the length.

On Linux AMD64, run the following from the repository root.

```sh
go run ./tools/benchmarks/native/runner search --compiler fairyc --samples 21
```

The runner rotates execution order and records individual nanosecond
samples and medians for a newline at the end of 256 KiB. It compares
the two Fairy backends with libc memchr and, when available, a GCC
reference with a handwritten AVX2 compare and mask extraction loop.
The C harness handles the loop control, byte index and remainder. This
measures one input distribution, not an overall language speed ratio.
