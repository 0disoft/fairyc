# 0609. RV64 virt supervisor boot

Status: experimental, Linux amd64 host. The existing [RV64GC object
contract](0607-rv64-board-abi.md) stays LP64D. Mixing that ABI with
a supervisor that starts without FP state would require a different
startup contract. The [kernel example](../../examples/rv64_kernel/README.md)
uses language 24, verified MIR and the LLVM freestanding subset with a
private RV64IMAC + Zicsr/Zifencei/Zicntr LP64 medany profile.

The embedded [manifest](../../internal/cdriver/rv64virt/board.json)
pins startup and linker script digests. OpenSBI owns the low 2 MiB.
The static image starts at 0x80200000 and ends before or at 0x84000000
with page-separated RX/R/RW loads, cleared BSS and a 64 KiB stack.
The upper 64 MiB of virt RAM is reserved for platform data. Startup
checks the DTB pointer range, alignment and magic only. It expects hart
zero, bare satp and SBI SRST. Only board_hart() and board_dtb() returning
usize are admitted as C imports. Both objects and the final ELF must
match the reviewed LLVM ISA attributes, stack alignment and soft-float
flags. Unresolved runtime helpers are rejected. Other toolchain attribute
encodings need review. No arbitrary board scripts, SMP, paging, device
drivers or physical hardware support is implied.

## System observations

[Raw samples and input hashes](../benchmarks/rv64-virt-420.json) from
Ubuntu amd64, QEMU TCG, 100 fresh instances per mode. Each invocation
reached the success marker and shut down. Values are nearest-rank
p50/p95 in microseconds at 10 MHz.

| Build | Reset through OpenSBI to entry | Entry through main return |
| --- | ---: | ---: |
| Development | 27116.3 / 33095.1 | 1043.0 / 1196.4 |
| Release | 26883.0 / 30533.1 | 99.9 / 109.8 |

The first rdtime includes virtual reset and firmware time. The delta
includes assembly initialization and the Fairy check, excluding final
console output and shutdown. These are emulator observations sensitive to
host scheduling. They do not estimate physical hardware latency.
