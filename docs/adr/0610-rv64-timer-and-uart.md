# 0610. RV64 virt UART and supervisor timer

Status: experimental on QEMU virt with OpenSBI. The [boot contract](0609-rv64-virt-boot.md)
still requires one hart, bare addressing, 128 MiB RAM, RV64 integer LP64 and
the reviewed startup. The [board manifest](../../internal/cdriver/rv64virt/board.json)
pins the two additional assembly files. The compiler includes the UART
API only for kernels importing it and the timer only with `--timer-irq`.

## Device operations

Only unsafe C calls can request the board mappings. The board owns the
mapping table for the lifetime of this boot. It checks an exact physical
address, width in bytes and rights. Each handle is a small selector, never a
pointer. A selector is usable only after its mapping was enabled. These
checks protect against mistakes within a trusted supervisor. They provide no
isolation from other privileged code.

| Address | Width | Rights | Register |
| --- | ---: | ---: | --- |
| 0x10000000 | 1 | 2 | UART transmit, write only |
| 0x10000005 | 1 | 1 | UART line status, read only |

`board_map(usize, usize, usize) -> usize` returns zero on rejection.
`board_read(usize) -> i32` reads one byte once, or returns -1 without
touching the device. `board_write(usize, i32) -> i32` writes one byte
and returns zero. It rejects a wrong handle or a value outside 0..255
with -1. All device operations assume the board UART has DLAB cleared.

[Ordinary volatile access](0601-volatile-and-mmio.md) and CPU atomics
retain their contracts. The [UART implementation](../../internal/cdriver/rv64virt/uart.S)
uses fence iorw,iorw on either side of an admitted access. A fence orders
I/O. Only a device-specific indication establishes completion. The example
polls line status bit 5 for transmit readiness and bit 6 for transmitter
empty. No readback of the transmit register occurs. Status samples can
consume device indications. This example owns that register exclusively.

## Timer execution

The flag requires a root `main::timer_event(q: edit []usize, tick: usize) -> i32`
with the kernel.irq execution profile. A compiler-generated LLVM bridge
constructs the private mutable slice while supervisor interrupts are masked.
The handler returns zero on success. Any other result, wrong trap cause,
unexpected sepc, failed SBI call or detected register or stack corruption
takes the normal board failure path. No foreign calls, allocation, waits,
recursion, floating point or vectors are permitted in this handler.

[Reviewed entry code](../../internal/cdriver/rv64virt/timer.S) admits one
supervisor timer interrupt per `board_timer_wait() -> i32`. The first call
arms SBI TIME. Each handler schedules a new deadline 100 timebase ticks
after its own work. The supervisor waits with global interrupts disabled,
then unmasks a pending STIP at a known instruction boundary. Delivery uses
stvec, a 16 KiB interrupt stack swapped via sscratch, an integer save frame,
and sret. The caller checks distinct 64-bit sentinels in x1 and x3..x31,
the original x2, a stack guard and the returned sequence. STIE is masked
during foreground work. This is a controlled delivery test, not a
preemptive scheduler or a count of elapsed wall-clock periods.

The exclusive 67-word buffer has count, cumulative drops, read index
and 64 FIFO slots. The Fairy example drops the newest event on saturation.
`board_pop() -> i32` removes one event or returns -1 when empty.
`board_dropped() -> i32` reads the drop counter. Positive sequence
numbers must fit i32. `board_timer_stop() -> i32` disarms the timer and
resets the sequence on success (zero). Drain outstanding events before
starting a new sequence. Queue storage and the drop counter persist.
There is no SMP, nesting, hardware timing guarantee or physical-device
ordering claim. Omit the timer flag and imports for polling-only builds.
