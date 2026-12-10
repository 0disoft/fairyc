Fairy C Linux ARM64 development preview

Verify the archive with its SHA-256 sidecar before extracting it. Keep the
license files with fairyc and fairyc-lsp. Run each executable with
--release-version to confirm the installed release stamp.

The compiler runs on little-endian Linux ARM64. Native C11 builds require
GCC 13 or later, glibc headers 2.39 or later and GNU binutils. Use
`fairyc experimental doctor-target aarch64-linux-gnu` to check discovery.
Select `--target aarch64-linux-gnu --cc gcc` explicitly with the experimental
build-workspace, run-workspace and build-lib commands.

The C library preview covers fixed-width integers and flat integer records.
See docs/abi/linux-arm64-preview.md in the source repository for examples,
the Linux ARM64 installation checks, and the local QEMU archive check.
