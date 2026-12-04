# ADR 0552: Minimal Windows GUI build inputs

- Status: Accepted for the minimal Windows prototype
- Date: 2026-11-08

The optional workspace-root `fairy.windows.json` uses schema
`fairyc.windows-build/v1`. It has a required `subsystem` of `console` or
`windows`, and optional `libraries`, `sources`, `resources`, and
`privateFunctions` string arrays. The private bindings extension applies to
the Go CLI workspace `build` and `run` path.
Unknown/duplicate fields, nulls, duplicate inputs and trailing JSON reject.
The existing language/package manifest v1 is unchanged.

Libraries are lowercase bare names ending in `.lib` (32 maximum), not paths,
response files or linker switches. Declared `.c` (16) and `.rc` (8) paths are
canonical portable ASCII paths relative to the root, at most 240 bytes, with
no parent, drive, backslash or symlink components. Text is bounded UTF-8,
nonempty and NUL-free: config 64 KiB, each native source 4 MiB, combined 32 MiB.
C sources use C11 and the existing profile/static CRT. C/RC include resolution
can use the project root and SDK: explicit native source is trusted code,
not a sandbox. Transitive headers/assets are not claimed hermetic.

GUI builds keep the Fairy `fn i32 main()` entry. The linker selects
`/SUBSYSTEM:WINDOWS` with the CRT's `mainCRTStartup`; it does not jump directly
to Fairy code or bypass CRT initialization. PE inspection requires the
explicitly selected subsystem; console-only inspection remains console-only.
Resource compilation uses the resolved SDK's x64 `rc.exe`, then links `.res`.
No shell command or raw compiler/linker flag is accepted from this config.

### Same-build C bindings

`privateFunctions` accepts up to 64 distinct qualified root-package function
names such as `main::decode`, each at most 240 ASCII bytes. A nonempty list
requires declared C sources. Missing, ambiguous, or unsupported roots fail the
build before native compilation. The C emitter retains these roots and their
reachable dependencies along with the normal entry point.

Every declared C source can opt in to the build-local aliases by defining
`FY_PROJECT_PRIVATE_BINDINGS` before including `fy_project.h`. Function aliases
use `fy_private_fn_` followed by the lowercase hex spelling of the qualified
name's UTF-8 bytes. Reachable root-package resources and records with private
layouts use `fy_private_type_` with the same encoding. A private binding can
only be used with the generated header and objects from its own build.

The Windows application driver compiles the generated C partitions and declared
C/RC inputs together. Generated function groups use a target size of 512 KiB
and keep each function whole. An individual function may exceed the group
target. The linker publishes a replacement only after the new image passes
the normal PE and unwind checks.

The config is native build input, read freshly for Windows workspace build/run,
separate from source lock, semantic cache and language identity. Native tests
retain console images and do not implicitly acquire application GUI settings.
Missing config preserves the current path. Build/link/resource failure must
not replace a previously published executable. Linux ignores this Windows-only
file. Compiler-host bootstrap never implicitly consumes application settings.

The Go input loader retains each declared file's inspected OS identity, size
and modification time, compares them with the opened handle before reading,
and rechecks that handle after reading. Replacement, observable in-place
changes, read/close failures and cancellation reject the entire project; no
partial C/RC snapshot reaches compilation. Only an absent config at initial
inspection selects the no-config path; disappearance after inspection is an error.
`windowsbuild.Load` keeps its signature. `LoadWithOptions` accepts one optional
`LoadOptions` value with per-call `Context`, `OpenRoot`, `Lstat` and `Open`
dependencies; nil fields retain the host filesystem and Background context.
Cancellation is cooperative between I/O calls with reads of at most 32 KiB,
not preemption of blocked filesystem calls. A growing input is probed only up
to its existing byte limit plus one; 100 consecutive empty successful reads
fail with `io.ErrNoProgress`. Metadata checks do not provide an atomic or
cryptographic snapshot against a writer that restores size and timestamps,
and transitive native inputs remain outside this boundary.

Initial UI integration uses a small project-owned C bridge for WndProc and
message handling, called through the existing unsafe C import boundary. No
retained Fairy callback, public export, raw Win32 SDK import generator or UI
framework is introduced. Native Go and Fairy driver completion is recorded
separately; a parser-only stage is not GUI execution evidence.

The [runnable window example](../../examples/win32_minimal/README.md) and
[local execution record](../development/windows-gui-build-20261108.md) cover
Go CLI, authored Fairy CLI/companion, both target profiles, resource loading,
console preservation and failed-build artifact preservation. Compiler-host
bootstrap remains a separate boundary from application GUI configuration.

References: Microsoft [subsystem](https://learn.microsoft.com/en-us/cpp/build/reference/subsystem-specify-subsystem),
[CRT entry points](https://learn.microsoft.com/en-us/cpp/build/reference/entry-entry-point-symbol),
[resource compiler](https://learn.microsoft.com/en-us/windows/win32/menurc/using-rc-the-rc-command-line-).
