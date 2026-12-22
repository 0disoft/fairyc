# Two-frame Sv39 ownership probe

Use the [virt prerequisites](../rv64_kernel/README.md). From this folder
run `fairyc lock` and
`fairyc experimental build-kernel --board rv64-virt --sv39 --locked`.
The image is build/rv64-virt/sv39.elf. For simultaneous timer and paging
use the [combined profile](../rv64_mixed/README.md).

From the repository root, set FAIRYC and OPENSBI to absolute paths and
run `sh examples/sv39/verify.sh /absolute/new/output`. The runner
builds development and release images. Each QEMU trace must contain,
in order, a guard load fault, a rolled-back mapping load fault, an
execute fault on RW, a load fault after detach and a store fault on R.
The sample then executes a fixed instruction pair through RX, rejects
double and stale returns, and checks zeroing on reacquisition. See
[ADR 0612](../../docs/adr/0612-page-ownership-and-long-mode.md).
