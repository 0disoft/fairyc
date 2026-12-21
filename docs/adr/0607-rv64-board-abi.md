# 0607 — Freestanding RV64 board calls and bulk memory

Implemented as an experimental object-only contract for `riscv64-none-elf`.

## Decision

Board startup code needs to call Fairy code and provide device-specific
functions without linking a hosted runtime. Use the existing native LLVM
backend, RV64GC and LP64D C calling convention. Startup calls `int32_t main(void)`
after establishing a stack and initializing memory. The caller owns the
linker script, entry point and handling of return and traps.

[Backend preflight](../../internal/backend/contract.go) admits fixed C
imports with link names matching `^board_[A-Za-z0-9_]+$`. The scalar set
is i32, u32, i64 and usize. Results may also be void. Parameters may also
be borrowed raw pointers to these scalars or u8. Pointers remain valid only
for the call. The board implementation must respect mutability and must not
retain or release the pointer. No pointer returns, aggregates, callbacks,
unchecked ownership, transfer or hosted effects. Foreign calls still require
unsafe code. The compiler cannot verify a board implementation.

The [generator](../../internal/llvmbackend/module.go) records the exact
admitted external names. The [ELF check](../../internal/cdriver/llvm.go)
rejects every other named undefined symbol, including compiler-generated
runtime calls. A prefix alone cannot authorize an ELF reference. A declaration
can disappear after optimization. No automatic C compilation or system
library linking is added to this target.

## Memory and failure behavior

The five [raw operations](../language/0016-native-ffi.md) share the native
null, zero-length and overlap checks. Hosted LLVM intrinsics can lower to
external library calls. Instead, [private byte loops](../../internal/llvmbackend/freestanding.go)
implement fill, directional transfer and unsigned lexicographic comparison.
Volatile byte operations prevent libc folding at the cost of vectorization.
Use ordinary live memory. This contract adds no device ordering, atomicity
or MMIO guarantee. Invalid dynamic inputs trap before the first access.
No OS error reporting or exception recovery is provided.

## Verification and fallback

[The example](../../examples/rv64_board/README.md) links against C and an
assembly harness. The [CLI tests](../../internal/cli/rv64_board_linux_amd64_test.go)
inspect both ELF profiles and exercise import and effect rejection. QEMU
user mode tests execution only. It cannot establish bootability or correct
hardware initialization. To revert, remove board calls and bulk operations
before returning to an older compiler. The object format is unchanged.
