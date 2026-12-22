# x86-64 Limine page-fault probe

Use Linux amd64 with Clang, ld.lld, xorriso, QEMU x86 system emulation,
SeaBIOS and [Limine v12.12.0](https://github.com/limine-bootloader/limine/releases/tag/v12.12.0).
The tested limine-binary.tar.gz digest is
`c79f417dbda8f431c6907f1306da83205fe4200130d7d5011786d290e860ff40`.
Set LIMINE to the extracted directory containing limine-bios.sys and
limine-bios-cd.bin. Both files are checked before packaging.

From this folder run `fairyc lock` and
`fairyc experimental build-kernel --board x86_64-limine --locked`.
This produces an ELF only. To package and boot both modes from the
repository root, set FAIRYC to the absolute compiler path and run
`sh examples/x86_64_kernel/verify.sh /absolute/new/output`. BIOS and
QEMU_DATA optionally override the SeaBIOS image and QEMU firmware
directory. No network or elevated privileges are required to run it.

Require the debug console marker `FAIRY-X64 LONG IDT WP-PF OK`, one
vector 14 protection write in the trace and isa-debug-exit status 33.
Status 35 indicates a board failure. A reboot or timeout is a failed test.
See [ADR 0612](../../docs/adr/0612-page-ownership-and-long-mode.md).
