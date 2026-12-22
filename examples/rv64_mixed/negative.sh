#!/bin/sh
# Use copies of the checked-in program. A timeout or missing marker is a failure.
set -eu
out=${1:?new absolute output directory}
case "$out" in /*) ;; *) exit 2;; esac
mkdir "$out"
for name in leaked unexpected; do
    dir="$out/$name"
    mkdir "$dir" "$dir/src"
    cp examples/rv64_mixed/fairy.toml "$dir"
    case "$name" in
        leaked) sed '/^        number(status, tx, dropped)/a\        assert(board_take(0) != 0)' examples/rv64_mixed/src/main.fy ;;
        unexpected) sed 's/board_probe(3)/board_probe(0)/' examples/rv64_mixed/src/main.fy ;;
    esac >"$dir/src/main.fy"
    (
        cd "$dir"
        "$FAIRYC" lock
        "$FAIRYC" experimental build-kernel --board rv64-virt --timer-irq --sv39 --locked
        timeout 15 qemu-system-riscv64 -machine virt -accel tcg -m 128M -smp 1 \
            -nodefaults -display none -serial stdio -monitor none -net none \
            -d int -D traps -bios "$OPENSBI" -kernel build/rv64-virt/rv64-mixed.elf >uart 2>&1
        test "$(grep -c FAIRY-RV64 uart)" = 1
        grep -qx 'FAIRY-RV64 FAIL' uart
        case "$name" in
            leaked) grep -qx '000070 000064 000006' uart ;;
            unexpected) grep -q 'tval:0x0000000040000000, desc=store_page_fault' traps ;;
        esac
    )
done
