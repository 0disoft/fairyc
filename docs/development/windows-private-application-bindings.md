# Windows same-build C bindings review

The Go CLI implementation and Windows build manifest are specified by
[ADR 0552](../adr/0552-minimal-windows-gui-build.md). The reproduction below
records the pre-implementation compiler and downstream patch.

## Reproduction

Brownie C `dd261b9f` pins Fairy C `v0.1.0-preview.5` with
`tools/fairyc-windows-stage088.patch` for Windows. Its
`tools/verify-windows-private-bindings.py` fixture calls a project C bridge
with a borrowed Fairy resource. The bridge includes `fy_project.h` and calls
the private Fairy function `main::decode` using the generated resource type.

An isolated copy of that fixture ran on Windows x64/MSVC against Fairy C
`74e058e5` built with Go 1.27.1, and against the hash-verified compiler from
Brownie C's toolchain pin. The unpatched compiler built and ran the ordinary C
bridge with exit 0. With `privateFunctions` set, `check --locked` still passed,
and `build --release --locked` returned 6 with `unknown Windows build field
privateFunctions`, preserving the previous executable. The patched compiler
built and ran the private call in development and release, including after an
earlier-sorting function changed the generated symbol numbering. Missing and
duplicate roots returned 6 with their respective diagnostics and preserved
the working executable. The seven-file downstream patch applies to `74e058e5`.

## Proposed Fairy C scope

1. Windows application input and reachability. Admit explicit, bounded,
   root-package function names alongside declared C sources. Brownie C uses
   the patch's 64-entry limit. Reject invalid, duplicate, ambiguous, missing
   and unsupported entries before native compilation. Keep explicit C-only
   roots reachable in verified MIR emission. Add checks that a build with no
   roots has the same manifest, lock and ordinary C bridge behavior.
2. Same-build C headers. Generate qualified-name aliases for the selected
   functions and the same-build root-package aggregate layouts that their C
   companions consume. Brownie C uses record and resource aliases through
   its runtime and worker broker, including types it names directly in C.
   Expose these aliases under `FY_PROJECT_PRIVATE_BINDINGS` in `fy_project.h`.
   Treat aliased layouts as private to the generated build. Exercise a C-only
   call, an aggregate borrow and stable alias spelling after renumbering.
3. Windows application partition compilation. Route the generated header,
   function-boundary partitions and declared C/RC sources through the existing
   Windows application driver. Evaluate this independently from manifest
   admission and pin a failure-preservation test for a multi-part build. The
   patch targets 512 KiB groups. The current partitioner can emit an individual
   oversized fragment, so that budget is not a hard size cap. Use an actual
   Brownie C development and release build to validate the grouping policy
   before dropping the downstream patch.

This proposal covers explicit C companions built and linked with their owning
Windows application. Exported ABI, retained callbacks and cross-build resource
layout compatibility require separate contracts. The unpatched authored
Windows CLI and companion still need equivalent coverage before claiming parity.
