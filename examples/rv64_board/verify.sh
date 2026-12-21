#!/bin/sh
# Run with an absolute compiler path or fairyc on PATH.
set -eu
ulimit -c 0
here=$(CDPATH='' cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
mkdir src
cp "$here/fairy.toml" .
clang --target=riscv64-none-elf -march=rv64gc -mabi=lp64d -ffreestanding -c "$here/board.c" -o board.o
clang --target=riscv64-none-elf -march=rv64gc -mabi=lp64d -c "$here/qemu.S" -o start.o

run_case() {
    expected=$1
    shift
    "${FAIRYC:-fairyc}" build --target riscv64-none-elf "$@"
    "${LD_LLD:-ld.lld}" -static -e _start start.o build/riscv64-none-elf/rv64-board.o board.o -o app
    status=0
    timeout 10 qemu-riscv64 ./app || status=$?
    if [ "$status" != "$expected" ]; then
        echo "expected $expected, got $status" >&2
        exit 1
    fi
}

verify() {
    cp "$here/src/main.fy" src/
    run_case 42 "$@"
    # Dynamic counts keep these invalid operations out of constant evaluation.
    for op in 'mem.copy_raw(p, p, n)' 'mem.copy_raw(ptr_byte_offset(p, 1), p, n - 1)' \
        'mem.move(empty, p, n)' 'mem.zero(empty, n)' 'mem.set(empty, 1, n)' \
        'discard mem.compare(empty, p, n)'; do
        printf 'Testing trap for %s\n' "$op"
        cat >src/main.fy <<FY
extern C board_count() -> usize
main() -> i32 {
    var value: i64 = 0
    unsafe {
        n := board_count()
        p := edit value as *i64
        var empty: *i64 = null
        $op
    }
    return 0
}
FY
        # Clang 21 emits unimp for llvm.trap (SIGILL on QEMU user mode).
        run_case 132 "$@"
    done
}
verify
verify --release
