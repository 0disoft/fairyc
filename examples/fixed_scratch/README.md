# Fixed scratch memory

Use Fairy C 4.1 or later and run from this directory. The [program](src/main.fy)
lends a subrange of a 128-byte local array to two functions. It checks
alignment, exact lengths, guard bytes and cursor preservation, then
reuses the storage for 100,000 updates. Both entry profiles must have
an empty effect set. See the [API and limitations](../../docs/language/0032-fixed-scratch.md).

```sh
fairyc lock
fairyc check --locked --cache
fairyc effects --json
fairyc run
```

On Linux AMD64 with Clang 21, GNU binutils, LLD and QEMU user mode,
link only the example object and a process entry stub. The stubs use
Linux's initial stack and exit syscall. These runs measure neither
firmware boot nor hardware interrupt behavior.

```sh
set -eu
mkdir -p build
clang --target=x86_64-none-elf -c ../x86_64_board/start.S -o build/x.o
clang --target=riscv64-none-elf -march=rv64gc -mabi=lp64d -c ../rv64_board/qemu.S -o build/rv.o
for opt in '' --release; do
    for target in x86_64-none-elf riscv64-none-elf; do
        fairyc build --target "$target" $opt
        obj="build/$target/fixed-scratch.o"
        nm -u "$obj" >build/imports.txt
        test ! -s build/imports.txt
    done
    ld -static -e _start build/x.o build/x86_64-none-elf/fixed-scratch.o -o build/xapp
    timeout 10 ./build/xapp
    ld.lld -static -e _start build/rv.o build/riscv64-none-elf/fixed-scratch.o -o build/rvapp
    timeout 10 qemu-riscv64 ./build/rvapp
done
```

A successful run exits zero. The static test executables have no host
heap library. The hosted compiler, linker and emulator have their own
memory use outside the program under test.
