# 0608. Freestanding x86-64 objects and board-owned startup

Status: experimental emission accepted. Language extensions deferred.

Linux AMD64 with Clang can emit little-endian ELF64 ET_REL objects for
`x86_64-none-elf`. Use SysV AMD64 LP64 with 16-byte stack alignment before
a call. Interrupts can overwrite space below the stack pointer, so compile
board code without a red zone like generated functions. No unwinding,
CRT, host runtime or automatic link. Only declared
[board imports](0607-rv64-board-abi.md) may be unresolved.
The target remains outside the supported host matrix.

## Prototype boundaries

1. **Placement today.** The [link probe](../../examples/x86_64_board/README.md)
   uses function sections. Assembly owns the entry in `.text.boot` and
   the linker keeps it ahead of `.text.*`. A writable load segment holds
   NOLOAD `.bss` bounded by `__bss_start` and `__bss_end`. Linux supplies
   zeroed storage and a stack. A real loader must establish long mode,
   map the image, initialize data, clear BSS, supply stack space and
   enable any generated SSE instructions. Before adding source section
   attributes, require a section allowlist, code/data flag checks and
   retention tests with linker garbage collection.
2. **Traps.** A failed check uses LLVM trap (UD2 on x86-64). The board
   owns the IDT and invalid-opcode vector 6. A future assembly stub may
   normalize a saved frame and call a non-returning board handler with
   a reason and read-only frame pointer. No hook symbol is reserved today.
   Require emulator evidence for stack alignment, nested faults and
   no re-entry at the faulting instruction before defining a handler ABI.
   RV64 needs a separate privilege-mode, mtvec and cause-register contract.
3. **Privileged assembly.** Retain the current checked instruction set.
   Prototype CSR operations on RV64 and control-register or interrupt
   operations on x86 only in board assembly. Compiler extensions require
   explicit target and privilege opt-in, modeled clobbers and ordering,
   rejection on hosted targets, emulator and hardware tests. Unsafe blocks
   alone grant no new instructions.

Rollback by rebuilding for the previous hosted target and startup path.
