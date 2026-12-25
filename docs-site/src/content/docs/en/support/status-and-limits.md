---
title: Current Support and Limitations
description: What works in Stage 0 Fairy C (v4.38.0 release) today, what is still incomplete, and what fairyc targets means.
---

Fairy C is an active **Stage 0 compiler prototype** licensed under `Apache-2.0 WITH LLVM-exception`. Knowing what works today versus what is still in progress helps set realistic expectations.

> **Verified snapshot**: `2026-12-23` · `v4.38.0` published release · commit [`972726047`](https://github.com/0disoft/fairyc/commit/9727260478b8cf284b676163b4e285edc2f6a7b2)

**[v4.38.0 · Release notes](https://github.com/0disoft/fairyc/blob/main/docs/ops/v4.38.0-notes.md)** — `riscv64-none-elf` · `x86_64-none-elf`. Experimental ELF objects only. The board supplies startup code and the linker script. **v4.38.0 covers the compiler and LSP only.** Independent operator verification is incomplete, and the Brownie transition review remains on hold.

> **Warning**: Do not use Fairy C for critical projects before `v7.7.0`. Once `v7.0.0` is released, all prior releases and downstream dependencies will be removed.

## What Works Today

- Prebuilt unsigned `fairyc` and `fairyc-lsp` releases (`v4.38.0`) for **Linux GNU AMD64** and **Windows AMD64**, plus a separate Apple Silicon (`macOS ARM64`) development preview
- Packages, local `[workspace]` path dependencies, explicit locking (`fairy.toml`, `fairy.lock`, `fairyc lock`), and native lock preparation (`fairyc prepare --all`, plus `prepare --host-library` / `build-lib --host-library --locked` on Linux GNU AMD64) on Linux AMD64 GCC and Windows AMD64 MSVC (Visual Studio 2022 17.11+)
- Verified image reuse on Windows AMD64 MSVC, locked native object reuse on Linux AMD64 GCC, MIR reuse (`fairyc check --locked --cache`), opt-in mixed-module bundles (`--v2 --mixed-modules`), and Wasm link caching
- C11 lowering, an LLVM native backend for selected Linux targets (`fairyc capabilities --matrix --json`), and an experimental `wasm32-unknown-emscripten` browser library target with checked JS/TypeScript bindings, `Frames v2` (`--frame-buffer-v2`), and language 24 browser parity (`v3.5`–`v4.38`)
- `fairyc-language/23` default console projects with tightened public C ownership boundaries (`@ffi_release`, `v7` interface evidence, `ownership-diff --contracts` / `--callers`, `migrate --from 2 --to 3 --check --json`)
- Opt-in `fairyc-language/24` execution contracts (`--template v4`, `[execution]`, `alloc`/`wait`/`device`/`submit`, `fairyc effects --json --trace`, `E7103`, review-bound `migrate --from 3 --to 4 --plan-effects --json` / `--accept-effects <sha256>`), plus `std.scratch` and `std.engine`
- `resource` ownership with automatic cleanup (`drop` in language 22–24, `cleanup` in language 20/21), checked borrows (`view`/`edit` in language 22–24, `ref`/`ref mut` in language 20/21), slice views, dependent lifetimes (`@depends_on`), and `@effects(...)`
- Checked integer arithmetic, binary32 (`f32`) arithmetic and checked conversions (`v3.12`–`v3.14`), and explicit error handling (`T fails E` / `try` / `catch` in language 22–24; `Option<T>` / `Result<T, E>` / `?` in language 20/21)
- Target-aware C ABI interop (`@repr(C)`, `extern C`, synchronous C callbacks, `fairyc bind`, `ffi-check`, `ffi-wrap --results`, `build-lib`, and SQLite/zlib/libpng/Win32/Brownie Wasm examples)
- Bundled Stage 0 SDK (`2.2.0` default for `fairyc-language/22`–`24`; `2.0.0` for `fairyc-language/21`) and offline reference commands (`fairyc language --json`, `fairyc examples --list`)

With MSVC + Windows SDK on Windows or GCC/Clang on Linux, you can build and run console tools, C interop libraries, and Win32 examples within this subset. Note that `fairyc targets` currently prints `supported: no` for both `x86_64-windows-msvc` and `x86_64-linux-gnu` because formal target-spec conformance and full stdlib coverage are not finished yet.

## Current Limitations

- **Not a finished universal toolchain**: Full platform coverage, arbitrary C++ compatibility, and general performance guarantees are not claimed.
- **Partial standard library**: Async runtimes, HTTP clients/servers, and cross-platform GUI toolkits are not included.
- **No remote package registry**: Dependencies use local paths and offline signed package bundles (`fairyc package-bundle`) rather than a public registry.
- **Language restrictions**: Generics are limited to constrained scalar/template uses, borrow-returning callbacks/closures are restricted (`E2104`, `E5104`), and `wasm32-unknown-emscripten` remains experimental and library-only.
