# RV64 virt system boot

From this directory with a 4.2 development compiler on PATH, use Clang
21.1.8 with the RISC-V backend, ld.lld 19.1.7, QEMU 10.2.1 and OpenSBI
1.8 generic dynamic firmware (tested on Ubuntu amd64). Set OPENSBI to
the absolute path of fw_dynamic.bin.

```sh
fairyc lock
fairyc experimental build-kernel --board rv64-virt --locked
qemu-system-riscv64 -machine virt -accel tcg -m 128M -smp 1 -nodefaults \
  -display none -serial stdio -monitor none -net none -bios "$OPENSBI" \
  -kernel build/rv64-virt/rv64-kernel.elf
```

Add `--release` to the build command to replace the development ELF.
Expect OpenSBI to announce S-mode, then one `FAIRY-RV64 OK` line
with two hexadecimal timer samples and shutdown. A trap, nonzero main
result or failed startup check produces `FAIRY-RV64 FAIL`. Check the
marker even when QEMU exits successfully.

The example checks hart and DTB handoff and exercises aligned scratch
reservation on a subslice. The kernel.irq constraint on memory_probe
checks effects only. Interrupts stay disabled. See the
[board contract](../../docs/adr/0609-rv64-virt-boot.md) for limits.
