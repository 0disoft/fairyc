# RV64 timer and UART

Use the [virt boot prerequisites](../rv64_kernel/README.md), plus
llvm-objdump. From this directory:

```sh
fairyc lock
fairyc experimental build-kernel --board rv64-virt --timer-irq --locked --release
qemu-system-riscv64 -machine virt -accel tcg -m 128M -smp 1 -nodefaults \
  -display none -serial stdio -monitor none -net none -bios "$OPENSBI" \
  -kernel build/rv64-virt/rv64-irq.elf
```

The UART prints `IRQ` before the first timer is armed. Expect
`100000 035999` on the next line followed by `FAIRY-RV64 OK` with
two hexadecimal timestamps and a clean shutdown. The second counter
counts deliberate drops on a full queue. The first event is drained
alone to exercise a nonzero ring head. Next come 999 groups of 100
and one group of 99. Exactly 64 of each group must survive in order.
The test checks all 64,001 dequeued sequence numbers and each empty
transition. See [ADR 0610](../../docs/adr/0610-rv64-timer-and-uart.md)
and [validation](../../VALIDATION.md#rv64-supervisor-timer).

The [QEMU observations](../../docs/benchmarks/rv64-irq-440.json) report
one run per mode. Kernel ticks include waiting, register instrumentation
and queue checks. They do not measure interrupt latency on hardware.
