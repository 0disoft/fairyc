---
title: Current Support and Limitations
description: What works in Stage 0 Fairy C (v3.29.0 release) today, what is still incomplete, and what fairyc targets means.
---

Fairy C is an active **Stage 0 compiler prototype** licensed under `Apache-2.0 WITH LLVM-exception`. Knowing what works today versus what is still in progress helps set realistic expectations.

> **Verified snapshot**: `2026-12-21` · `v3.29.0` published release · commit [`4c6664aa`](https://github.com/0disoft/fairyc/commit/4c6664aa)

[main · v3.30.0 · Development notes](https://github.com/0disoft/fairyc/blob/main/docs/ops/v3.30.0-notes.md) — `riscv64-none-elf` · `x86_64-none-elf`. Experimental ELF objects only. The board supplies startup code and the linker script.

> **Warning**: Do not use Fairy C for critical projects before `v7.7.0`. Once `v7.0.0` is released, all prior releases and downstream dependencies will be removed.

## What Works Today

- Prebuilt unsigned `fairyc` and `fairyc-lsp` releases (`v3.29.0`) for **Linux GNU AMD64** and **Windows AMD64**, plus a separate Apple Silicon (`macOS ARM64`) development preview
- Packages, local `[workspace]` path dependencies, explicit locking (`fairy.toml`, `fairy.lock`, `fairyc lock`), and native lock preparation (`fairyc prepare --all`) on Linux AMD64 GCC and Windows AMD64 MSVC (Visual Studio 2022 17.11+)
- Verified image reuse on Windows AMD64 MSVC, locked native object reuse on Linux AMD64 GCC, MIR reuse (`fairyc check --locked --cache`), opt-in mixed-module bundles (`--v2 --mixed-modules`), and Wasm link caching
- C11 lowering, an LLVM native backend for selected Linux targets (`fairyc capabilities --matrix --json`), and an experimental `wasm32-unknown-emscripten` browser library target with checked JS/TypeScript bindings (`v3.5`–`v3.29`)
- `fairyc-language/23` default console projects with tightened public C ownership boundaries (`@ffi_release`, `v7` interface evidence, `ownership-diff --contracts` / `--callers`, `migrate --from 2 --to 3 --check --json`)
- `resource` ownership with automatic cleanup (`drop` in language 22/23, `cleanup` in language 20/21), checked borrows (`view`/`edit` in language 22/23, `ref`/`ref mut` in language 20/21), slice views, dependent lifetimes (`@depends_on`), and `@effects(...)`
- Checked integer arithmetic, binary32 (`f32`) arithmetic and checked conversions (`v3.12`–`v3.14`), and explicit error handling (`T fails E` / `try` / `catch` in language 22/23; `Option<T>` / `Result<T, E>` / `?` in language 20/21)
- Target-aware C ABI interop (`@repr(C)`, `extern C`, synchronous C callbacks, `fairyc bind`, `ffi-check`, `ffi-wrap --results`, `build-lib`, and SQLite/zlib/libpng/Win32/Brownie Wasm examples)
- Bundled Stage 0 SDK (`2.2.0` default for `fairyc-language/22` and `23`; `2.0.0` for `fairyc-language/21`) and offline reference commands (`fairyc language --json`, `fairyc examples --list`)

With MSVC + Windows SDK on Windows or GCC/Clang on Linux, you can build and run console tools, C interop libraries, and Win32 examples within this subset. Note that `fairyc targets` currently prints `supported: no` for both `x86_64-windows-msvc` and `x86_64-linux-gnu` because formal target-spec conformance and full stdlib coverage are not finished yet.

## Current Limitations

- **Not a finished universal toolchain**: Full platform coverage, arbitrary C++ compatibility, and general performance guarantees are not claimed.
- **Partial standard library**: Async runtimes, HTTP clients/servers, and cross-platform GUI toolkits are not included.
- **No remote package registry**: Dependencies use local paths and offline signed package bundles (`fairyc package-bundle`) rather than a public registry.
- **Language restrictions**: Generics are limited to constrained scalar/template uses, borrow-returning callbacks/closures are restricted (`E2104`, `E5104`), and `wasm32-unknown-emscripten` remains experimental and library-only.
