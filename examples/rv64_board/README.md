# RV64 board import example

Build from this directory with a Fairy C compiler implementing
[ADR 0607](../../docs/adr/0607-rv64-board-abi.md) and Clang 21 on Linux.

```sh
fairyc check --backend native --target riscv64-none-elf
fairyc build --target riscv64-none-elf --release
llvm-nm -u build/riscv64-none-elf/rv64-board.o
```

The only unresolved names are `board_count` and `board_check`. The C
implementation lends no storage to Fairy and reads the borrowed integer
only during the call. The example checks zero lengths with null pointers,
fill, copy, unsigned comparison and both directions of overlapping movement.

For a Linux user-mode smoke test, put `qemu-riscv64`, `clang`, `ld.lld` and
`timeout` on PATH. Run `sh verify.sh`. Optionally set FAIRYC and LD_LLD to
absolute executable paths. The script uses a temporary workspace and
checks both development and release builds. A valid run returns 42.
Six negative cases per profile intentionally produce illegal instruction
messages with Clang 21 and QEMU 10.2. The script itself returns zero on success.

The test-only qemu.S exits through a Linux syscall after calling main.
For a physical board, supply startup code and a linker script instead.
No kernel, board image, interrupt handler or system library is included.
