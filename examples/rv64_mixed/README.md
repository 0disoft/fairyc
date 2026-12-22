# RV64 timer and Sv39 rehearsal

Use the [virt prerequisites](../rv64_kernel/README.md) with llvm-objdump.
Set FAIRYC and OPENSBI to absolute paths. Run from the repository root.

```sh
out=$(mktemp -d)
go run ./tools/dev/fairyc-rv64-boot --mixed "$out/boots" >"$out/mixed.json"
sh examples/rv64_mixed/negative.sh "$out/negative"
```

In the extracted Linux kit, use `bin/probe` instead of `go run ./tools/dev/fairyc-rv64-boot`.
The probe keeps development and release ELFs and a UART transcript and
QEMU interrupt trace for each of 100 cold boots per mode. It emits
`fairyc.rv64-mixed/v1` only after all observations pass. Counts in
each profile apply per boot. Tick arrays have one entry per boot.
Use a new evidence directory on each invocation.

For a single build run `fairyc lock` in this example directory, then
`fairyc experimental build-kernel --board rv64-virt --timer-irq --sv39 --locked`.
The output is build/rv64-virt/rv64-mixed.elf.

| After timer tick | Expected exception | Virtual address |
| ---: | --- | --- |
| 1 | Guard load | 0x40002000 |
| 2 | Execute on RW | 0x40000000 |
| 3 | Load after unmap | 0x40000000 |
| 4 | Store on R | 0x40000000 |
| 6 | Load after frame return | 0x40000000 |

Tick 5 checks the RX entry returning 42. Tick 7 checks fresh ownership,
stale handles and scrubbing after both frames have been acquired again.
The two owners and their mappings must be released before shutdown.
Expect `000070 000064 000006` immediately before the boot success line.
The IRQ queue must return exactly ticks 1 through 64, followed by empty.
The other six events are deliberate full-queue drops. The negative runs
require a failure marker for a leaked raw frame and an unexpected store.

This is a single-hart controlled delivery test. SBI deadlines remain
armed across mapping operations. Only the wait window enables supervisor
timer delivery. It does not test arbitrary preemption, SMP or real
interrupt latency. See the [trap contract](../../docs/adr/0612-page-ownership-and-long-mode.md#combined-rv64-profile).
