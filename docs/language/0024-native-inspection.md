# Native inspection and microbenchmarks (2.16)

From [native_backend](../../examples/native_backend), inspect an optimized
function on Linux AMD64 using the Go CLI and Clang.

```sh
fairyc inspect src/main.fy --function fib --asm --registers --cost --vectorization --release
fairyc inspect --function fib --registers --target riscv64-linux-gnu --release
```

The existing file and function selectors filter a JSON array after whole-module
compilation. Use a qualified name to disambiguate duplicate function names.
`functionLine` is the one-based start line of the containing function in the
loaded snapshot when known. Inlined instructions and loop remarks need not
originate on that line.

## Reading a row

- `--asm` adds `assembly` from the function label through its ELF size directive.
  Use `emit --asm` for the complete listing, including separate constant pools.
- `--registers` adds sorted, distinct explicit register spellings. Subregisters
  remain distinct. Implicit uses and simultaneous liveness are outside the
  count. `maxVectorRegisterBits` measures the widest named x86 XMM/YMM/ZMM
  register. It is null for RVV or absent evidence. A scalar float can use XMM.
- `spillLoads` and `spillStores` count instructions carrying Clang Reload and
  Spill comments, including folded operations. Missing annotations yield null.
  These counts include annotated saves and restores and exclude unmarked stack
  accesses. They cannot establish the cause of register pressure.
- Both switches expose the target, CPU mode, release flag, source specialization,
  stack usage and `instructionCount`. The count is also available with `--cost`.
  It counts static assembly instructions, including pseudo-instructions, excluding
  labels, directives, comments and blank lines. Missing function bodies give
  null. It does not measure dynamic instructions, CPU cycles or linked image size.
- `--vectorization` retains positive `vectorizationRemarks` and adds
  `vectorizationDetails` with pass, event name, kind (Passed, Missed, Analysis)
  and available single-line message arguments from Clang's optimization record.
  A function can contain successful and missed transformations. No remarks
  means no evidence. See [cost and bounds](0017-incremental-native.md).

The default inspection omits listings and register lists. No inspection
command executes the program or publishes build artifacts.

## Linux AMD64 benchmarks

Run from the repository root with Python 3, a C toolchain and Clang.

```sh
go run ./tools/benchmarks/native/runner run --compiler /absolute/path/to/fairyc --samples 9 > results.json
```

The [runner](../../tools/benchmarks/native/runner/) builds the same language 22
workspace twice in a temporary directory with release flags. It compares Fairy
C's C and native LLVM backends. The C companion supplies disjoint static arrays,
a monotonic clock and reference checks. Only the four static address getters
use unchecked FFI. The buffers stay live until exit. Each input contains 262144
elements. This size is divisible by all three reduction widths.

| Case | Timed work |
| --- | --- |
| integer | Checked multiply, add and accumulation |
| scale_f32 | In-place floating-point scaling via the shared hardware helper |
| copy | Copy 1 MiB between disjoint arrays |
| newline | Search 256 KiB for a final newline with four 32-byte comparisons per block |
| vector_sum | 16-lane AVX-512F sum with masked tail, then AVX2 or four-lane fallback |
| invert_gray | Invert grayscale intensities stored in 32-bit slots |
| branches | Three-way scoring of pseudorandom input |

Every process validates all seven outputs. Each backend gets one discarded
warmup process. Measured rounds alternate backend order, with the same kernel
order inside each fresh process. Timings include kernel call overhead and
clock reads. Compilation, process startup, initialization, validation and
printing are outside timed intervals. The JSON contains raw nanoseconds,
medians, sample count, compiler identity and process CPU affinity. A failed
check aborts the run. No universal speedup or assembly comparison is implied.
For repeatability, keep CPU affinity, toolchains and machine load constant.
