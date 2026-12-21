# Native C calls and memory in Fairy C 2.8

In a trusted copy of [native_ffi](../../examples/native_ffi), try the
following commands on Linux AMD64 with Clang available.

```sh
fairyc check --backend native
fairyc emit --ir
fairyc build --backend native --release --cache
./build/native-ffi
fairyc build --backend native --target riscv64-linux-gnu --release
qemu-riscv64 -cpu rv64,v=false build/riscv64-linux-gnu/native-ffi
```

The RV64 build also requires riscv64-linux-gnu-gcc and static RV64GC
libraries. The example passes a 24-byte record by value and lends a pointer
to a local integer. The C function changes the integer and returns a modified
record through the target's indirect result convention.

## Boundaries

- Linux builds accept fixed-signature external C calls using supported integer
  scalars, raw pointers, [natural records](0015-backend-contract.md) or a void
  result. Signatures must match the linked code. The compiler checks Fairy
  declarations and MIR, and cannot verify the behavior of the C implementation.
  The usual unsafe and ownership rules apply. See [native resource cleanup](0022-native-ownership.md).
  Use the C backend for callbacks and private function exports. The interpreter rejects foreign declarations.
  Freestanding RV64 and x86-64 accept only checked [board imports](../adr/0607-rv64-board-abi.md)
  with a `board_` link name, integer scalars and call-scoped borrowed pointers.
- Use ordinary ASCII C identifiers. The entry symbol main, the fy_ prefix,
  _Exit, abort and memcmp are reserved in this preview.
- Linux LLVM builds load the existing fairy.linux.json sources and libraries.
  Clang compiles AMD64 companions and the cross GCC compiles RV64 companions
  as C11. Libraries follow the objects in manifest order. A [final hit](0017-incremental-native.md)
  skips linking. Each actual link recompiles C inputs and reads headers again.
  The LLVM --locked option checks Fairy sources only. Use the C backend for
  verified native inputs. IR, inspection and backend checks require no C link.

## Memory

Raw scalar reads, writes, casts, pointer arithmetic and address conversions
use the [existing pointer rules](0005-surface-syntax-v0.md). Volatile access
requires a non-null, naturally aligned address. Unaligned integer operations
use byte alignment. The compiler barrier orders compiler operations within
one thread. It provides no inter-thread synchronization.

Linux and freestanding RV64 support mem.zero, mem.set, mem.copy_raw, mem.move and mem.compare.
A zero count permits null pointers. With a positive count null pointers abort,
and copy_raw rejects overlap. Use move for overlapping storage. Comparison
returns -1, 0 or 1. The caller must ensure accessible, live storage for the
entire range. Freestanding RV64 uses local byte loops and traps on invalid
dynamic inputs. The SDK slice helpers mem.fill and mem.copy remain excluded.
