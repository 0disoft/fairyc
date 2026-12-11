# Linux ARM64 C11 development preview

The Go compiler exposes the opt-in `aarch64-linux-gnu` target for
little-endian Linux with LP64, GCC 13 or later, glibc 2.39 or later and GNU
binutils. The target reports emission availability and retains the physical
ARM64 validation requirement in its evidence. Windows and Linux AMD64 keep
their existing default targets.

On Linux ARM64, use native `gcc` and `ar`. On Linux AMD64, place
`aarch64-linux-gnu-gcc` and `aarch64-linux-gnu-ar` with the matching target
sysroot on PATH. The compiler probes the selected GCC triple and target glibc
headers before compiling and checks the ELF machine on the result.

```text
fairyc check
fairyc experimental target-spec aarch64-linux-gnu
fairyc doctor --target aarch64-linux-gnu --json
fairyc experimental doctor-target aarch64-linux-gnu
fairyc experimental build-workspace --target aarch64-linux-gnu --cc gcc --profile low --output build/app --locked --json
```

On Ubuntu AMD64, [target-specific doctor](../cli/command-contract.md#target-specific-doctor)
reports `build=cross`, `execution=target-host-required` and
`distribution=preview`. Check `compilerReady` and `archiverFound` separately.
On Linux ARM64, build and execution are native while distribution remains
opt-in. Under QEMU the ARM64 binary sees the guest architecture. Use the
outer smoke receipt for the execution environment.

`doctor-target` probes the same GCC and target glibc headers used by the
explicit build. On Linux AMD64 it probes the cross compiler. On Linux ARM64
it probes native GCC. The stable `doctor` and `targets` commands retain their
AMD64 behavior.

The build accepts generated C11 and works offline with installed tools.
`--json` emits the workspace build receipt with the selected target, compiler,
lock, SDK and executable digest. Use `--profile optimized` for the optimized
profile. The ARM64 executable runs directly on a Linux ARM64 host. The explicit
`experimental run-workspace` command also requires that host architecture.
The application preview covers generated C11 without project C extensions.

## Static libraries for CMake and C++23

The base bundle includes a C11 header, GNU static archive, ABI interface and
verification receipt. Bundle verification is offline and checks the ARM64 ELF
object and exported symbols without finding a compiler. The admitted boundary
covers fixed-width integers and flat `@repr(C)` records of those integers up
to 16 bytes. For this subset the AAPCS64 rules use up to two general registers
per record, or place the whole argument on the stack when it cannot fit.
[Arm AAPCS64 argument and result rules](https://github.com/ARM-software/abi-aa/blob/main/aapcs64/aapcs64.rst#68parameter-passing)

Use `--cmake` to add `FairyCConfig.cmake` for the `FairyC::Exports` target.
Use `--cxx23` to make the public header usable from C++23 with C linkage.
The archive is still built as C11. Both options use the same C ABI v1
symbols and record layouts.

```text
fairyc experimental build-lib --target aarch64-linux-gnu --cc gcc --locked --abi-records --cmake --cxx23 --output build/arm.zip --export main::identity=fairy_identity
fairyc verify-library build/arm.zip
```

Extract the ZIP and point `FairyC_DIR` at that directory. A C project can
link the imported target from an ordinary C11 source. For C++23, use
`project(consumer LANGUAGES CXX)`, include the same header from a C++ source,
and link the same target. CMake 3.25 or newer checks the configured consumer
compiler at configure time for little-endian AArch64 Linux with LP64, GCC
13 or newer and glibc 2.39 or newer.

```cmake
cmake_minimum_required(VERSION 3.25)
project(consumer LANGUAGES C)
find_package(FairyC CONFIG REQUIRED)
add_executable(consumer consumer.c)
target_link_libraries(consumer PRIVATE FairyC::Exports)
```

For a cross build, configure CMake with an AArch64 Linux GCC toolchain and
its target sysroot. Add `--bundle-name <name>` with `--cmake` for a
separately named target. [Naming and verification](c-abi-v0.md#cmake-consumer-bundle)

## Preview archive and physical installation check

From a clean candidate checkout on Linux AMD64 or Linux ARM64, build the
opt-in archive with the distribution Go toolchain:

```sh
node tools/linux-release/pack.mjs --target aarch64-linux-gnu --release-version <tag>
```

Keep `fairyc-linux-arm64-preview-candidate.tar.gz`, its `.sha256` sidecar,
and the packaging `receipt.json` together. Cross-packaging verifies both Go
binary identities and the archive round trip. Its receipt records
`lsp_protocol: not-run` because the AMD64 packer does not launch the ARM64
binaries. The `packaging` object records the build host, mode (`cross` or
`native`) and execution (`not-run` or `identity-and-lsp`). Smoke receipts
retain this evidence under `archive.packaging`. Older package receipts
without it remain readable with unknown build origin.

On a physical Linux ARM64 host with GCC, G++, GNU binutils, Go, Node.js
and CMake 3.25 or newer, verify the archive sidecar and extract the archive
to a fresh directory.
From a checkout at the exact candidate commit, run:

```sh
node tools/release-candidate-smoke.mjs --target aarch64-linux-gnu --installed <absolute-extracted-directory> --release-version <tag> --revision <full-commit> --package-receipt <receipt.json> --physical-host
```

Pass `--physical-host` only when the operator has confirmed a physical
ARM64 machine. A successful run records `physical_validation` as
`operator-confirmed`. The flag is an operator declaration, not hardware
attestation. It is rejected with QEMU or on Linux AMD64. Native runs
without it and all QEMU runs record `pending`.

The smoke records archive and installed-file hashes, the release version
stamps, GCC/glibc discovery and language-server initialization. The installed
compiler builds and runs a locked app in both profiles and verifies a static
C ABI bundle. Standalone C and relocated CMake C11 and C++23 consumers check
scalar calls, record returns, and a two-word record at the integer register
boundary. The consumers check both a record that occupies the last two
argument registers and a record that goes on the stack when only one register
remains. The checks distinguish every preceding, record, and following
argument by position.
The CMake checks also exercise configure-time rejection of a target mismatch.
Retain the successful `fairyc.release-arm64-preview-smoke/v1` receipt with
`physical_validation: operator-confirmed`
before publishing an ARM64 preview archive. The AMD64 release candidate
record covers the two AMD64 installers.

## Installed archive check under QEMU

On Linux AMD64 or WSL AMD64, use the same archive, package receipt and
candidate checkout. Put `qemu-aarch64`, the AArch64 GCC and G++ cross
compilers, GNU binutils and CMake on PATH. Pass the absolute sysroot directory
that contains `lib/ld-linux-aarch64.so.1`.

```sh
node tools/release-candidate-smoke.mjs --target aarch64-linux-gnu --installed <absolute-extracted-directory> --release-version <tag> --revision <full-commit> --package-receipt <receipt.json> --qemu-sysroot <absolute-target-sysroot>
```

| Validation | Linux ARM64 native | Linux AMD64 with QEMU |
| --- | --- | --- |
| Archive and installed-file hashes, compiler and LSP identity | Checked | Checked |
| LSP initialize, locked low and optimized builds, executable status | Native | Emulated |
| Standalone C11, CMake C11 and CMake C++23 call checks | Native | Emulated |
| Native `experimental run-workspace` in both profiles | Checked | Pending native execution |
| Receipt schema | `fairyc.release-arm64-preview-smoke/v1` | `fairyc.release-arm64-emulation-smoke/v1` |

The receipts identify the execution host and checked capabilities. Native
ARM64 execution and the physical validation record remain prerequisites for
turning the preview into stable target support. Windows and Linux AMD64
retain their default targets. The ARM64 route remains explicit and opt-in.

## Source cross-build check

```sh
go test -count=1 ./internal/cli -run '^TestLinuxARM64Preview(BuildAndConsumer|CMakeConsumers)$' -v
```

For local emulation on Linux AMD64, install QEMU user mode and set
`FAIRYC_ARM64_QEMU_SYSROOT` to the directory containing the target's
`lib/ld-linux-aarch64.so.1`. The tests use the AArch64 cross GCC and G++
and run the generated application and both consumer languages under QEMU.
Keep host GCC and G++ on PATH for the wrong-target rejection checks.
Use the physical installation check for ARM64 release evidence.
