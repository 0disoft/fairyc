# Fairy C

**English** | [한국어](README.ko.md) | [Español](README.es.md) | [中文](README.zh.md) | [Français](README.fr.md) | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — a cat fairy holding a turquoise C medallion" width="540">
  </picture>
</p>

Fairy C (`.fy`) is an experimental native systems programming language for small executables and libraries that need predictable memory ownership and C call costs without a garbage collector or a heavy runtime. The current `fairyc` compiler is a Stage 0 prototype written in Go that lowers verified programs to C11 and builds native binaries with your system C toolchain.

[Documentation](docs-site/src/content/docs/en/index.md) ·
[Language Reference](docs/development/source-of-truth-language-and-backend.md) ·
[CLI Contract](docs/cli/stable-cli-contract-v0.md) ·
[Releases](https://github.com/0disoft/fairyc/releases)

## At a Glance

- **Explicit resource ownership**: `resource` types carry `drop { ... }` blocks that run automatically when a live value leaves scope, instead of relying on manual `free()` pairs.
- **Compile-time borrow checking**: Lend read-only (`view T`) or exclusive mutable (`edit T`) access without overlapping mutation conflicts or dangling references.
- **Checked arithmetic and explicit errors**: Integer overflow, division by zero, and out-of-bounds accesses trap instead of wrapping silently, and `result[T, E]` requires explicit handling or `try` propagation.
- **Explicit capability tags**: Functions declare side effects such as `@effects(console)` or `@effects(filesystem)` in their signatures.
- **Narrow C ABI boundary**: Call existing C APIs with `extern C`, or export Fairy C functions as a static library and C header via `fairyc build-lib`.
- [Native memory operations](docs/language/0005-surface-syntax-v0.md#native-memory-operations) cover raw pointers, SIMD and Linux x86-64 inline assembly. In `unsafe` code, you must establish raw pointer bounds and lifetime. Ownership and borrow checks still apply.

The Go Stage 0 compiler supports C11 and a native LLVM backend for selected Linux targets. Use `fairyc capabilities --matrix --json` for fixed vector support.

[Fairy C · fairyc-language/22 · SDK 2.2.0](docs/language/0021-language-sdk.md)

```fairyc
use std.bytes
use std.io

@effects(console)
greet() -> i32 fails bytes.BufferError {
    var buf := try bytes.with_capacity(64)
    _: usize = try bytes.append(edit buf, b"Hello, Fairy C!\n")
    data := bytes.view(view buf)
    written := io.write_bytes(data) catch err {
        return 1
    }
    return 0
}

@effects(console)
main() -> i32 {
    code := greet() catch err {
        return 1
    }
    return code
}
```

*(Note: `buf` is a `bytes.Buffer` resource and cleans up automatically when `greet()` returns.)*

<a id="human-quickstart"></a>
## Quickstart

### Install

<!-- published-release:start -->
Download the [v2.102.0 release and SHA-256 sidecars](docs/ops/release.md#published-linux-and-windows-amd64-release)
for Linux GNU AMD64 or Windows AMD64. Verify the archive before extracting it,
keep the license files with the executables, and run `fairyc --release-version`
to confirm the installed version.
<!-- published-release:end -->

Prebuilt `fairyc` and `fairyc-lsp` binaries do not require Go or Bun at runtime:

- **Windows (amd64)**: Install [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc) (*Desktop development with C++* workload) for native compilation and testing. WSL2 is not required.
- **Linux (GNU amd64)**: Install GCC (preferred) or Clang for native builds (see the [Task Manager CLI example](examples/task_manager_cli/README.md)).
- **From source**: See [Building the Windows compiler](DEVELOPMENT.md#building-the-windows-compiler-binary) or [Contributing](CONTRIBUTING.md).

Run `fairyc doctor` to verify host C toolchain discovery, or follow the [installation smoke guide](docs/ops/release.md#local-installation-smoke). Source checking (`fairyc check`) runs even without a C toolchain installed.

### Create, Check, Test, and Run

`fairyc new` creates a starter package (`fairy.toml`, `src/main.fy`, `tests/main.fy`, `README.md`, `.gitignore`) without overwriting existing directories:

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

On Windows AMD64 (Visual Studio 2022 17.11 or later) and Linux AMD64 GCC, run `fairyc prepare --all` to create [native build and run locks](docs/cli/command-contract.md#stable-build-policy) before using `fairyc build --locked` or `fairyc run --locked` (add `--dry-run --json` to preview changes without writing the lock).

For a language 20 project, start with `fairyc migrate --plan`. Always run `fairyc lock` before `check --locked`. See the [language 21 migration guide](docs/adr/0577-language-21-ownership-and-explicit-locks.md). Run `fairyc test --list --json` to inspect test identities, or `--native` to compile and execute each test as an isolated native binary.

Use `fairyc doctor --workspace --json` to inspect sources, toolchain, cache
and offline readiness. [Reviewed builds](docs/adr/0586-reviewed-build-evidence.md)
record native inputs without changing the approved source lock.

## CLI Commands

| Command | Purpose |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|win32>]` | Create a new console (`v2` / language 22 by default, `v1` for language 21) or Win32 desktop starter package |
| `fairyc check [--locked]` | Run syntax, type, borrow, and effect checks without writing the lock |
| `fairyc check --locked --cache` | [Reuse verified MIR across package and module edits](docs/adr/0581-module-and-nominal-mir-reuse.md) |
| `fairyc prepare [--release \| --all] [--dry-run] [--json]` | [Prepare native build and run locks](docs/cli/command-contract.md#workspace-preparation) on Linux AMD64 GCC and Windows AMD64 MSVC |
| `fairyc lock [--native]` | Record source and optional native inputs in `fairy.lock` |
| `fairyc package-bundle export --v2` / `verify` / `import` / `build` | [Check scoped signers, reuse matching packages and record build evidence](docs/adr/0585-signed-package-bundles-v2.md) |
| `fairyc package-bundle export` / `import` | [Transfer signed package cache records offline](docs/adr/0579-package-reuse-and-signed-bundles.md) |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | Inspect C headers, verify target-aware ABI bindings, diff header upgrades, and suggest handle contracts |
| `fairyc ffi-check <module> --header <header>` | [Check C adapter declarations](docs/adr/0582-ffi-contract-and-header-checks.md) and ownership reports |
| `fairyc ffi-wrap <module> [--check <header>]` | Generate or check C11 ownership helpers |
| `fairyc ownership-diff --templates <before> <after>` | Compare [generic signatures and return origins](docs/adr/0584-generic-reuse-and-contract-review.md) |
| `fairyc ownership-diff <before> <after>` | Compare [public ownership contracts](docs/adr/0578-dependent-resources-and-ownership-review.md) across two workspaces |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | Check formatting or preview automated fixes |
| `fairyc migrate --plan` | Preview migration from older language revisions |
| `fairyc build [--release] [--locked]` | Compile a native executable under `build/` (reusing unchanged objects on Linux AMD64 GCC and verified images on Windows AMD64 MSVC) |
| `fairyc build --plan \| --locked --cache --explain-cache[=v2] --timings` | Plan builds and report image reuse, MIR decisions, and native calls on stderr |
| `fairyc run [--release] [--locked] [-- <args...>]` | Build and run a temporary native binary with stdin and exit code forwarded |
| `fairyc test [--native] [--release] [--locked]` | Run tests in the semantic interpreter or as isolated native binaries |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | Build a C-consumable static library archive and generated header |
| `fairyc package [--locked] [--json]` | Build and verify an unsigned portable ZIP for Windows desktop apps |
| `fairyc inspect` / `fairyc layout` / `fairyc emit` / `fairyc profile` | Inspect generated code, optimization reports, struct/SoA layouts, IR/asm, and PGO profiles |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | Read bundled language metadata and standalone example programs offline |
| `fairyc capabilities --matrix --json` | Query backend and fixed vector support |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | Print diagnostic fix guidance or trace ownership paths |
| `fairyc doctor` / `fairyc targets` | Inspect host C toolchain setup and target support |

*`fairyc experimental ...` subcommands are unstable compiler-development tools. `fyc` is reserved for future short alias adoption (`fc` is not used).*

## C Interoperability and Windows Desktop Apps

- **Resource cleanup**: Try [SQLite](examples/sqlite_resource/README.md), [zlib](examples/zlib_resource/README.md), and [libpng](examples/libpng_resource/README.md) with successful calls, failed acquisition, early returns, and multi-resource ownership verification (`bind --suggest-contracts` and `ffi-check --ownership-report --strict`).
- **Dependent lifetimes**: [Track shared aliases, close children early and inspect ownership in the editor](docs/adr/0583-dependent-cleanup-and-editor-ownership.md).
- **C interoperability**: Import foreign C functions and synchronous, call-bounded, non-capturing callbacks using `extern C` (see the [C callback interop example](examples/c_interop_callback/README.md)), or export scalar and record ABIs for C callers with [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) on Windows amd64 and Linux GNU amd64 (see [installed C consumer checks](VALIDATION.md#local-release-candidate-checks)).
- Follow a connection and statement through seven paths in the [SQLite ownership walkthrough](examples/sqlite_resource/README.md).
- [Trace SQLite ownership during a file scan](examples/sqlite_index/README.md#trace-ownership-during-a-real-scan) and reproduce two compile-time ownership diagnostics.
- **Windows desktop apps**: Generate a standalone Win32 starter with `fairyc new my-tool --uid example.my-tool --template win32`, then build and verify a portable ZIP with `cd my-tool`, `fairyc lock`, `fairyc check --locked` and `fairyc package --json` (Windows x64 with MSVC and Windows SDK). See [Win32 desktop tooling](tools/win32_app/README.md), the [minimal Win32 GUI example](examples/win32_minimal/README.md), and [Win32 async job modules](modules/win32_jobs/README.md).

## Build Footprint

In the [Fairy-only `2026-11-03` snapshot](docs/benchmarks/fairy-20261103/README.md) (`many-modules`, 16 modules, Windows/amd64 `dev`, compiler and C toolchain excluded), retained build outputs plus cache measured **140.5 KiB** (`143,837` bytes) after 20 sequential source edits. See [benchmark methodology](docs/benchmarks/README.md) and the [file-search CLI benchmark](docs/benchmarks/file-search/README.md) for cross-language comparisons and measurement boundaries.

## Status and Documentation

The [Apple Silicon development preview](docs/abi/apple-silicon-preview.md)
uses a separate macOS ARM64 target and installation check.

This repository hosts the Stage 0 Go prototype compiler and language contracts, not a self-hosted or production compiler.

| Topic | Document |
| --- | --- |
| Architecture & language rules | [ARCHITECTURE.md](ARCHITECTURE.md) · [Language & Backend](docs/development/source-of-truth-language-and-backend.md) |
| Documentation & source-of-truth index | [docs/README.md](docs/README.md) · [Source of Truth](docs/development/source-of-truth.md) |
| CLI contract & validation | [Stable CLI Contract](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| Phase progress & prototype examples | [Phase Status](docs/development/phase-status.md) · [Implementation Status](docs/development/implementation-status.md) · [Prototype Usage](docs/development/prototype-usage.md) |
| Contributing | [CONTRIBUTING.md](CONTRIBUTING.md) |

## Reporting Issues and Security

Open bug reports and feedback in [GitHub Issues](https://github.com/0disoft/fairyc/issues) with your `fairyc --release-version` (or commit hash), OS and C toolchain version, a minimal reproducible snippet, expected vs. actual behavior, and compiler diagnostics.

Do not post credentials, confidential source, or vulnerability details in public issues; report security issues directly to the maintainer.

## License

[Apache-2.0 WITH LLVM-exception](LICENSING.md) ([LICENSE](LICENSE) · [LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION)) for project-owned components (editor packages under `editors/` use `Apache-2.0`). See [LICENSING.md](LICENSING.md), [NOTICE](NOTICE), and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for scope and third-party notices.
