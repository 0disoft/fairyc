#!/bin/sh
# Run from the repository root. Keep ELF and QEMU evidence in a fresh directory.
set -eu
out=${1:?new absolute output directory}
case "$out" in /*) ;; *) exit 2;; esac
mkdir "$out"
cp -R examples/sv39/src examples/sv39/fairy.toml "$out/"
cd "$out"
"$FAIRYC" lock
cat >expected <<'TRACE'
0000000040002000 load_page_fault
0000000040000000 load_page_fault
0000000040000000 exec_page_fault
0000000040000000 load_page_fault
0000000040000000 store_page_fault
TRACE
for mode in development release; do
    set --
    if [ "$mode" = release ]; then set -- --release; fi
    "$FAIRYC" experimental build-kernel --board rv64-virt --locked --sv39 "$@"
    cp build/rv64-virt/sv39.elf "$mode.elf"
    timeout 20 qemu-system-riscv64 -machine virt -accel tcg -m 128M -smp 1 \
        -nodefaults -display none -serial stdio -monitor none -net none \
        -d int -D "$mode.trace" -bios "$OPENSBI" -kernel "$mode.elf" >"$mode.log" 2>&1
    grep -q 'Domain0 Next Mode .*S-mode' "$mode.log"
    test "$(grep -c FAIRY-RV64 "$mode.log")" = 1
    grep '^FAIRY-RV64 OK ' "$mode.log"
    sed -nE 's/^.*tval:0x([0-9a-f]+), desc=([a-z]+_page_fault).*$/\1 \2/p' "$mode.trace" >"$mode.faults"
    diff -u expected "$mode.faults"
    sha256sum "$mode.elf"
done
