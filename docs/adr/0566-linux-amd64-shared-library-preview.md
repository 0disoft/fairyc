# ADR 0566 – Linux AMD64 shared C library preview

- Accepted on 2026-12-11

`build-lib --shared` selects a Linux AMD64 ELF bundle for the C ABI v1
scalar and flat-record boundary. The compiler checks the header declarations
and record layout against the interface report before compiling with
`-fPIC`. It links with an export map and a SONAME equal to the packaged
filename. The linker rejects unresolved definitions and text relocations.

The bundle's shared verification receipt ties the header, interface report
and ELF image to their digests. `verify-library` compares the declared
symbols, SONAME and dependencies with the ELF. The stable static ZIP,
receipt and CMake contracts retain their existing behavior.

The [consumer guide](../abi/linux-amd64-shared-preview.md) defines
relocation and dynamic loading in the preview. The local tests link a
consumer and run a second consumer using `dlopen` after moving the bundle.
