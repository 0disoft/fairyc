# ADR 0562: Linux native application C inputs

- Status: Accepted for the Go Stage 0 CLI prototype
- Date: 2026-12-04

The optional workspace-root `fairy.linux.json` uses schema
`fairyc.linux-build/v1`. It declares one to 16 C source paths in `sources` and
may declare `privateFunctions`. Native Linux workspace `build` and `run`
read this manifest freshly. The source lock and language manifest are
independent of the native input. A missing manifest selects the existing
Linux build path. A declared source that is missing fails the build.

The manifest is bounded to 64 KiB and rejects unknown or duplicate fields,
nulls and trailing JSON. Source paths are distinct, root-relative portable
ASCII `.c` paths up to 240 bytes long. The loader rejects directory traversal
and symlink components, checks opened identity and file metadata, and reads
at most 4 MiB per C file and 32 MiB in total. It compiles the captured UTF-8
source bytes. Declared C code and its transitive includes are trusted native
inputs. The original source directory and workspace root are available to
the preprocessor. [ADR 0576](0576-linux-library-linkage.md)
extends this contract with ordered library names. Raw flags stay excluded.

The private function list uses the same qualified names and alias spelling
as [Windows same-build C bindings](0552-minimal-windows-gui-build.md#same-build-c-bindings).
C companions define `FY_PROJECT_PRIVATE_BINDINGS` before including
`fy_bootstrap.h`. The generated header and aliases belong to the same Linux
application build. Private roots extend normal C emission reachability.
Ordinary C source inputs also work with an omitted `privateFunctions` list.

The partition driver builds the generated program, declared C snapshots and
runtime for the same profile and toolchain. It inspects the objects and linked
ELF before publication. Manifest, emission, compile or link failure preserves
the previous executable. The private Fairy-authored GNU companion packet
path retains its own input contract.
