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
fairyc experimental doctor-target aarch64-linux-gnu
fairyc experimental build-workspace --target aarch64-linux-gnu --cc gcc --profile low --output build/app --locked --json
```

`doctor-target` probes the same GCC and target glibc headers used by the
explicit build. On Linux AMD64 it probes the cross compiler. On Linux ARM64
it probes native GCC. The stable `doctor` and `targets` commands retain their
AMD64 behavior.

The build accepts generated C11 and works offline with installed tools.
`--json` emits the workspace build receipt with the selected target, compiler,
lock, SDK and executable digest. Use `--profile optimized` for the optimized
profile. The ARM64 executable runs directly on a Linux ARM64 host. The explicit
`experimental run-workspace` command also requires that host architecture.
Project C extensions through `fairy.linux.json` and C++23 output remain outside
this development lane.

Build a verified C ABI bundle from one or more explicit exports.

```text
fairyc experimental build-lib --target aarch64-linux-gnu --cc gcc --locked --abi-records --output build/arm.zip --export main::identity=fairy_identity
fairyc verify-library build/arm.zip
```

The bundle includes a C11 header, GNU static archive, ABI interface and
verification receipt. Bundle verification is offline and checks the ARM64 ELF
object and exported symbols without finding a compiler. The admitted boundary
covers fixed-width integers and flat `@repr(C)` records of those integers up
to 16 bytes. For this subset the AAPCS64 rules use up to two general registers
per record, or place the whole argument on the stack when it cannot fit.
[Arm AAPCS64 argument and result rules](https://github.com/ARM-software/abi-aa/blob/main/aapcs64/aapcs64.rst#68parameter-passing)

## Preview archive and physical installation check

From a clean candidate checkout on Linux AMD64 or Linux ARM64, build the
opt-in archive with the distribution Go toolchain:

```sh
node tools/linux-release/pack.mjs --target aarch64-linux-gnu --release-version <tag>
```

Keep `fairyc-linux-arm64-preview-candidate.tar.gz`, its `.sha256` sidecar,
and the packaging `receipt.json` together. Cross-packaging verifies both Go
binary identities and the archive round trip. Its receipt records
`lsp_protocol: not-run` because the AMD64 packer cannot launch the ARM64 binaries.

On a physical Linux ARM64 host with native GCC, GNU binutils, Go and Node.js,
verify the archive sidecar and extract the archive to a fresh directory.
From a checkout at the exact candidate commit, run:

```sh
node tools/release-candidate-smoke.mjs --target aarch64-linux-gnu --installed <absolute-extracted-directory> --release-version <tag> --revision <full-commit> --package-receipt <receipt.json>
```

The smoke records archive and installed-file hashes, the release version
stamps, GCC/glibc discovery and language-server initialization. The installed
compiler builds and runs a locked app in both profiles and verifies a static
C ABI bundle. A separately compiled C consumer checks scalar calls, record
returns, and a record argument that spills to the stack. Retain the successful
`fairyc.release-arm64-preview-smoke/v1` receipt before publishing an ARM64
preview archive. The AMD64 release candidate record covers the two AMD64
installers.

## Source and emulation check

```sh
go test -count=1 ./internal/cli -run '^TestLinuxARM64PreviewBuildAndConsumer$' -v
```

For local emulation on Linux AMD64, install QEMU user mode and set
`FAIRYC_ARM64_QEMU_SYSROOT` to the directory containing the target's
`lib/ld-linux-aarch64.so.1`. The test then runs the generated application and
C consumer under QEMU.
