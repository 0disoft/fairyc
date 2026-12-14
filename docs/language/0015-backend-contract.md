# Backend checks and record ABI in Fairy C 2.8

Try the [record example](../../examples/abi_records) with the development Go CLI.

```sh
fairyc lock
fairyc check --backend interpreter --locked
fairyc check --backend c --locked
fairyc check --backend native --locked
fairyc check --backend native --target riscv64-linux-gnu
fairyc doctor --target riscv64-linux-gnu --json
fairyc build --backend native --release
```

The shared check scans verified MIR for target and operation restrictions.
It groups incompatible features by function, removing duplicate messages.
When that scan passes, the selected backend checks its own representation
constraints. C prepares its application emission plan. LLVM walks its lowering
rules without writing IR. The interpreter prepares the program without running
it. A passing check cannot establish linker availability, foreign library
behavior or runtime success. A rejected native build never silently switches
to C. The C backend remains the default.

## Record transport

C and LLVM use the same ordered record description, target layout engine
and C ABI classifier. The C compiler assigns physical registers for C output.
The LLVM boundary uses the signature plan to marshal arguments and results,
keeping fields in their natural LLVM aggregate types inside functions.

The native subset accepts nonempty @layout(C) structs with integer fields,
nested records of the same kind, and admitted fixed arrays. Existing language
array limits apply. See [external calls](0016-native-ffi.md) for raw pointer arguments.
Floating-point records,
packed and over-aligned records are outside this LLVM subset. Use the C
backend where appropriate. This feature does not introduce public LLVM
library exports or change the stable C library interface.

- SysV AMD64 assigns small integer aggregates to one or two integer registers
  if they fit. A two-register argument spills as a whole when registers run
  out. Larger records use by-value memory arguments and indirect returns.
- RV64 Linux and the object-only experiment use LP64D layout. Fixed integer
  aggregates up to 16 bytes use up to two argument registers. With a single
  register left, the second chunk goes on the stack. Larger records pass by
  address. An indirect result reserves a0. The classifier also models the
  hard-float exception and register exhaustion for fixed signatures. See
  the [RISC-V calling convention](https://riscv-non-isa.github.io/riscv-elf-psabi-doc/).
- The example contains an 8-byte header, 16-byte packet and 24-byte envelope.
  The tests link a GCC caller against LLVM definitions and a separately
  compiled LLVM caller against GCC definitions. The harness uses private
  symbols for this comparison only.

## Differential verification

On Linux AMD64 with GCC and Clang, run the following from the repository.
Set the variable as shown to require the RV64 cross compiler and QEMU as
well. Use baseline RV64GC-compatible startup libraries.

```sh
FAIRYC_V25_RV64=1 go test -count=1 ./internal/cabi ./internal/cli -run 'Test(V25|LP64D)' -v
```

The suite groups 1024 deterministic input cases into 16 executable programs.
Each assertion compares against an independent integer calculation in Go.
The cases use records, bounds-checked indexing, SIMD lane selection,
multiplication, division, remainder and shifts. Seven additional programs
check trap categories and process statuses. The interpreter, GCC and Clang
C builds, and LLVM builds must agree. The RV64 lane runs with V disabled.
To reproduce one batch use `-run '^TestV25Differential$/^batch_03$'`.
