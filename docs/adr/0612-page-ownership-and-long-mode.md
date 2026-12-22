# 0612. Supervisor page ownership and x86-64 entry

Status: experimental, single CPU, QEMU system emulation on Linux amd64.
Both profiles use language 24, verified MIR, the LLVM freestanding object
path and a static link with compiler-owned startup. They share the link
driver and retain architecture-specific ELF and import checks. Neither
requires Linux system calls. Keep external firmware and loaders outside
the compiler distribution.

## RV64 Sv39

The [virt boot contract](0609-rv64-virt-boot.md) starts with bare satp.
With `--sv39`, startup installs three-level tables before calling main.
The image is limited to the first 2 MiB from 0x80200000. All leaves are
4 KiB. Code is RX, constants R, state and stack RW. The UART page remains
mapped. The two physical test frames have no identity alias. The mapping
window starts at 0x40000000 with two slots, a permanently invalid guard
and a temporary scrub slot. See [board assembly](../../internal/cdriver/rv64virt/sv39.S)
and the [RISC-V supervisor specification](https://docs.riscv.org/reference/isa/priv/supervisor.html).

The RV64 native backend admits a resource with one usize field and no
hosted drop effects. The [Fairy example](../../examples/sv39/src/main.fy)
uses separate Frame and Mapping resources. A successful bind borrows
the owner through @depends_on. Moving the owner before closing its child
is E1110. @closes ends the dependency. Repeated use after move is E1101.
Drop glue detaches the live mapping or returns the frame. A provisional
mapping is dropped on the early return when a second attachment fails.
The runtime separately checks unsafe calls and rejects stale tokens.

| Unsafe board operation | Result |
| --- | --- |
| board_take(index) | Frame token after scrubbing, zero if busy or invalid |
| board_attach(frame, slot, rights) | Mapping token or zero. Rights 1, 3, 5 select R, RW, RX |
| board_detach(mapping) | Zero after clearing the PTE and completing sfence.vma, otherwise -1 |
| board_return(frame) | Zero only for a live unmapped frame, otherwise -1 |
| board_probe(operation) | Fixed self-test accesses, including the reviewed RX probe returning 42 |

Tokens carry an epoch, kind and frame index. Acquisition stops at epoch
exhaustion. Each owner admits one active mapping. Permission changes
require detachment and a new handle. The single-hart board uses a full
local translation fence before permitting reuse and fence.i when attaching.
Only explicit fault probes can resume. They check scause, stval and sepc
and resume at a fixed continuation. Other traps take the failure path.
This is a trusted supervisor experiment. There is no process isolation,
SMP shootdown or general allocator.

## Combined RV64 profile

With both `--timer-irq` and `--sv39`, the existing board import tables
and [kernel.irq restrictions](0610-rv64-timer-and-uart.md) both apply.
A single direct-mode trap vector uses sscratch to switch to the mapped
16 KiB interrupt stack. Its 256-byte frame holds sepc at offset 0,
the original stack pointer at offset 16, and the remaining integer
registers at their architectural index times eight. Before the window
opens, the board records the expected stack pointer and window kind
in the first two words of the interrupt stack. On entry it redirects
nested traps to failure and masks supervisor interrupts.

An interrupt requires the timer window, supervisor timer cause 5 and
the exact wait continuation. A synchronous trap requires the page
window and the fixed probe's expected cause, stval and sepc. Only that
probe substitutes the reviewed page continuation. Both paths restore
the saved stack pointer and registers through the same sret path.
Other traps outside these windows fail. No IRQ can change a page table.
SBI TIME stays armed between waits but STIE stays masked in foreground
code. The board still admits one hart and controlled delivery only.

Before reporting success the combined startup checks both owner and
mapping records and the four alias PTEs, including guard and scrub.
The [mixed workload](../../examples/rv64_mixed/README.md) checks frame
reuse, exact fault order and queue accounting on every boot.

## x86-64

The [Limine entry](../../internal/cdriver/x86limine/start.S) requests
[protocol base revision 3](https://github.com/limine-bootloader/limine-protocol/blob/trunk/PROTOCOL.md).
The [runner](../../examples/x86_64_kernel/verify.sh) pins the two BIOS
CD binaries by hash. Limine establishes long mode and mappings. Entry
checks the revision and EFER.LMA, installs a 64 KiB aligned stack, clears
BSS, installs all 256 IDT entries and enables CR0.WP. The static image
uses separate RX/R/RW loads. The SysV main function has no red zone.

Only board_protect() returning i32 is admitted. It attempts one byte
write in read-only data. Vector 14 accepts only a supervisor protection
write with error 3 at the designated RIP and CR2. It resumes with iretq
and verifies the byte stayed 42. A missing, repeated or unexpected fault
cannot produce the success marker. Other vectors stop at the failure path.
External interrupts stay disabled. The board does not implement the RV64
page allocator, timers or a production exception dispatcher.

Omit --sv39 to use the previous RV64 polling profile. Use the existing
[x86 object path](0608-x86-64-freestanding.md) independently of Limine.
