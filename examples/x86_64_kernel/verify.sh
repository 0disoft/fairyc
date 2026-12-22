#!/bin/sh
# Limine v12.12.0 BIOS CD files. Bootloader binaries are not vendored.
set -eu
out=${1:?new absolute output directory}
case "$out" in /*) ;; *) exit 2;; esac
check=$PWD/examples/x86_64_kernel/fault.awk
boots=1
if [ "$#" -gt 1 ]; then
    test "$#" = 2 && test "$2" = --repeat || exit 2
    : "${BIOS:?set BIOS for repeat runs}"
    boots=100
fi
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
if [ "$boots" = 100 ]; then
    qemu-system-x86_64 --version >qemu.version
    sha256sum "$FAIRYC" "$BIOS" iso/limine-bios-cd.bin iso/limine-bios.sys >inputs.sha256
fi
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
    i=1
    while [ "$i" -le "$boots" ]; do
        base=$mode
        if [ "$boots" = 100 ]; then base=$(printf '%s-%03d' "$mode" "$i"); fi
        rc=0
        timeout 20 qemu-system-x86_64 "$@" -machine q35 -accel tcg -cpu qemu64 \
            -m 128M -smp 1 -boot d -cdrom "$mode.iso" -display none -vga none \
            -net none -no-reboot -monitor none -serial "file:$base.serial" \
            -d int -D "$base.trace" -debugcon stdio -device isa-debug-exit,iobase=0xf4,iosize=4 \
            >"$base.log" 2>&1 || rc=$?
        printf '%s\n' "$rc" >"$base.exit"
        test "$rc" = 33
        printf 'FAIRY-X64 LONG IDT WP-PF OK\n' | cmp - "$base.log"
        awk -f "$check" "$base.trace"
        if [ "$boots" = 1 ]; then
            cat "$base.log"
            grep 'v=0e ' "$base.trace"
        else
            gzip -n -1 "$base.trace"
            sha256sum "$base.exit" "$base.log" "$base.serial" "$base.trace.gz" >>boots.sha256
        fi
        i=$((i+1))
    done
    if [ "$boots" = 100 ]; then
        sha256sum "$mode.elf" "$mode.iso" >>inputs.sha256
        echo "$mode 100/100 IDT and CR0.WP"
    fi
    sha256sum "$mode.elf"
done
