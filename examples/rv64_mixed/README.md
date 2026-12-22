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

## IRQ measurements

Use the same prerequisites as for the mixed probe. Run
`bin/probe --metrics /absolute/new/directory` from the Linux kit or use
`go run ./tools/dev/fairyc-rv64-boot --metrics /absolute/new/directory`
in the checkout. The new directory holds both ELFs, UART transcripts
and interrupt traces. Save stdout separately. The report schema
`fairyc.rv64-virt-metrics/v1` identifies QEMU. It never contributes a
physicalBoard pass.

The compiler option `--irq-metrics` applies only to the combination of
`--timer-irq` and `--sv39` on rv64-virt. The first rdcycle follows the
IRQ stack swap, frame reservation and t0 spill. The second follows sret,
interrupt masking and preservation of t0 in sscratch. This delta includes
instrumentation, register checks in the handler and SBI rearming. It
excludes time waiting for the timer, the foreground sentinel checks and
UART printing. It does not measure interrupt assertion to service.
Cycle counts are distinct from the firmware timebase. Never convert
cycles using timerHz.

The startup fills the interrupt stack above its two guard words with
0xa5. The deepest changed eight-byte word estimates peak usage across
timer and page traps. Unwritten reservations and coincidental matching
bytes can understate usage. A saturated watermark fails the rehearsal.
The foreground prints 70 IRQ-CYCLES records, five PAGE-RETURN records
after the checked continuations and an IRQ-STACK record in hexadecimal.
Each mode summarizes 7,000 cycle deltas using nearest rank p50, p99 and
maximum and records the largest stack watermark over 100 boots.

## Independent physical captures

No hardware target is implied by the virt linker script. Do not flash a
virt ELF to a physical board. An independently reviewed board port needs
compatible supervisor counters, UART code, startup and an identity-mapped
load region. The following reader audits existing captures only.

Freeze the operator's profile.json and its SHA-256 before the first boot.
The JSON object has these required fields.

| Field | Meaning |
| --- | --- |
| schema | fairyc.rv64-physical/v1 |
| model | Exact OpenSBI Platform Name |
| firmwareSHA256 | Lowercase SHA-256 of firmware.bin |
| ramStart, ramEnd | Integer byte addresses bounding the kernel's usable RAM, end exclusive |
| timerHz | Integer OpenSBI timebase frequency |
| uart, uartBase, baud | Platform Console Device name, integer MMIO address and serial baud rate |
| elfSHA256 | Object with development and release hashes of the two ELF files |

Keep firmware.bin, development.elf, release.elf and raw UART files
development-001.log through development-100.log and release-001.log
through release-100.log alongside profile.json. Preserve original line
endings. Each independent boot must include the OpenSBI banner, platform,
timer, console, S-mode handoff and next address followed by the same
measurement protocol. Keep boot identity and power-cycle evidence with
the operator. The reader verifies the profile pin, image hashes and ELF
load ranges, checks the recorded board fields, rejects QEMU banners and
duplicate logs, then emits original byte hashes and per-mode results.

```sh
bin/probe --physical "$capture_dir" "$approved_profile_sha256" >review.json
```

The result remains requires-review. A serial transcript cannot establish
physical provenance, the actual loaded binary, wiring, baud rate, or
operator independence. Confirm these against the board and the frozen
profile before using the [external review flow](../../tools/consumer-v4/README.md#external-observations).
Leave the physicalBoard lane unexecuted if no hardware is available.
