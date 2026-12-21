# x86-64 linker probe

From this folder on Linux AMD64 with Fairy C, Clang and GNU binutils:

```sh
set -eu
fairyc experimental target-spec x86_64-none-elf
fairyc build --target x86_64-none-elf --release
dir=build/x86_64-none-elf
clang --target=x86_64-none-elf -ffreestanding -mno-red-zone -c board.c -o "$dir/board.o"
clang --target=x86_64-none-elf -c start.S -o "$dir/start.o"
ld -static -T layout.ld -o "$dir/probe" "$dir/start.o" "$dir/x86-board.o" "$dir/board.o"
readelf -hSW "$dir/x86-board.o"
readelf -lSW "$dir/probe"
status=0
"$dir/probe" || status=$?
test "$status" = 42
```

The relocatable has a `.text.main` section. The linked ELF starts in
`.text.boot`. The board function checks zero-initialized BSS and reads
42 through a borrowed pointer. The harness uses the Linux stack and
exit syscall. For hardware, supply your own startup, memory map and
exception vectors as described in [ADR 0608](../../docs/adr/0608-x86-64-freestanding.md).
