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

## Repeated regression

From the kit or checkout root, set absolute FAIRYC, LIMINE and BIOS paths.
Use the same QEMU_DATA override as for the single run if required.

```sh
work=$(mktemp -d)
sh examples/x86_64_kernel/verify.sh "$work/boots" --repeat
gzip -dc "$work/boots/development-001.trace.gz" >"$work/one.trace"
sh examples/x86_64_kernel/check-trace.sh "$work/one.trace"
(cd "$work/boots" && sha256sum --quiet -c inputs.sha256 && sha256sum --quiet -c boots.sha256)
```

Each mode builds one ISO and starts 100 fresh QEMU processes. Each boot
must exit with status 33, emit exactly one successful debug line and
raise exactly one supervisor write protection fault. The register dump
at that fault must have CR0.WP set, CR2 at the constant page, and the
fixture's 4096-byte IDT at 0xffffffff80003000. The checker rejects altered
fault codes, addresses, WP bits, IDT limits and duplicate records.
Keep the raw serial data, exit status, debug output, compressed traces,
QEMU version and checksums. Input checksums include absolute paths to
external tools and firmware on the measurement host. Without --repeat,
the usual two uncompressed traces remain available.
