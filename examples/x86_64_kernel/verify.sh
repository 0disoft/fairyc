#!/bin/sh
# Limine v12.12.0 BIOS CD files. Bootloader binaries are not vendored.
set -eu
out=${1:?new absolute output directory}
case "$out" in /*) ;; *) exit 2;; esac
mkdir "$out"
cp -R examples/x86_64_kernel/src examples/x86_64_kernel/fairy.toml "$out/"
cd "$out"
mkdir iso
cp "$LIMINE/limine-bios-cd.bin" "$LIMINE/limine-bios.sys" iso/
sha256sum -c - <<'SUMS'
cea2d2852def3906591acdb0da22617ce9efc1cd3dca0a8f72dd14ab96366578  iso/limine-bios-cd.bin
b1bba82bcb9088ea9d0b6089598aaa0c5fff0f26b0820b9babeb50146b408e55  iso/limine-bios.sys
SUMS
cat >iso/limine.conf <<'CONF'
timeout: 0
serial: yes
/Fairy
    protocol: limine
    path: boot():/kernel.elf
CONF
"$FAIRYC" lock
for mode in development release; do
    set --
    if [ "$mode" = release ]; then set -- --release; fi
    "$FAIRYC" experimental build-kernel --board x86_64-limine --locked "$@"
    cp build/x86_64-limine/x86-64-kernel.elf "$mode.elf"
    cp "$mode.elf" iso/kernel.elf
    xorriso -as mkisofs -b limine-bios-cd.bin -no-emul-boot -boot-load-size 4 \
        -boot-info-table -o "$mode.iso" iso >"$mode.iso.log" 2>&1
    set --
    if [ -n "${BIOS:-}" ]; then set -- -bios "$BIOS"; fi
    if [ -n "${QEMU_DATA:-}" ]; then set -- "$@" -L "$QEMU_DATA"; fi
    rc=0
    timeout 20 qemu-system-x86_64 "$@" -machine q35 -accel tcg -cpu qemu64 \
        -m 128M -smp 1 -boot d -cdrom "$mode.iso" -display none -vga none \
        -net none -no-reboot -monitor none -serial "file:$mode.serial" \
        -d int -D "$mode.trace" -debugcon stdio -device isa-debug-exit,iobase=0xf4,iosize=4 \
        >"$mode.log" 2>&1 || rc=$?
    test "$rc" = 33
    grep -Fx 'FAIRY-X64 LONG IDT WP-PF OK' "$mode.log"
    test "$(grep -c 'v=0e ' "$mode.trace")" = 1
    grep 'v=0e e=0003 i=0 cpl=0 .*CR2=ffffffff80001000' "$mode.trace"
    sha256sum "$mode.elf"
done
