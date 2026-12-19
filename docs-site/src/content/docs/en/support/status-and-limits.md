---
title: Current Support and Limitations
description: What works in Stage 0 Fairy C (v2.95.0) today, what is still incomplete, and what fairyc targets means.
---

Fairy C is an active **Stage 0 compiler prototype**. Knowing what works today versus what is still in progress helps set realistic expectations.

> **Verified snapshot**: `2026-12-19` · `v2.95.0` · commit [`abaea5ae`](https://github.com/0disoft/fairyc/commit/abaea5ae)

## What Works Today

- Prebuilt unsigned `fairyc` and `fairyc-lsp` releases for **Linux GNU AMD64** and **Windows AMD64**, plus a separate Apple Silicon (`macOS ARM64`) development preview
- Packages, local `[workspace]` path dependencies, explicit locking (`fairy.toml`, `fairy.lock`, `fairyc lock`), and native lock preparation (`fairyc prepare --all`) on Linux AMD64 GCC and Windows AMD64 MSVC (Visual Studio 2022 17.11+)
- Verified image reuse on Windows AMD64 MSVC, locked native object reuse on Linux AMD64 GCC, and MIR reuse via `fairyc check --locked --cache`
- C11 lowering plus an LLVM native backend for selected Linux targets (`fairyc capabilities --matrix --json` reports fixed vector support)
- `resource` ownership with automatic cleanup (`drop` in language 22, `cleanup` in language 20/21), checked borrows (`view`/`edit` in language 22, `ref`/`ref mut` in language 20/21), slice views, dependent lifetimes (`@depends_on`), and `@effects(...)`
- Checked integer arithmetic, explicit error handling (`T fails E` / `try` / `catch` in language 22; `Option<T>` / `Result<T, E>` / `?` in language 20/21)
- Target-aware C ABI interop (`@repr(C)`, `extern C`, synchronous C callbacks, `fairyc bind --review | --suggest-contracts | --compare-header`, `ffi-check`, `ffi-wrap`, `build-lib`, and SQLite/zlib/libpng/Win32 examples)
- Bundled Stage 0 SDK (`2.2.0` default for `fairyc-language/22`; `2.0.0` for `fairyc-language/21`) and offline reference commands (`fairyc language --json`, `fairyc examples --list`)

With MSVC + Windows SDK on Windows or GCC/Clang on Linux, you can build and run console tools, C interop libraries, and Win32 examples within this subset. Note that `fairyc targets` currently prints `supported: no` for both `x86_64-windows-msvc` and `x86_64-linux-gnu` because formal target-spec conformance and full stdlib coverage are not finished yet.

## Current Limitations

- **Not a finished universal toolchain**: Full platform coverage, arbitrary C++ compatibility, and general performance guarantees are not claimed.
- **Partial standard library**: Async runtimes, HTTP clients/servers, and cross-platform GUI toolkits are not included.
- **No remote package registry**: Dependencies use local paths and offline signed package bundles (`fairyc package-bundle`) rather than a public registry.
- **Language restrictions**: Generics are limited to constrained scalar/template uses, borrow-returning callbacks/closures are restricted (`E2104`, `E5104`), and `f32`/`f64` are primarily for `@repr(C)` C layouts and selected vector/kernel features.
