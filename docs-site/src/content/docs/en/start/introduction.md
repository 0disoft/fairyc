---
title: Introduction
description: Why Fairy C exists, what syntax ideas it uses in language 23 (and opt-in language 24), and how it compares to Brownie C.
---

Writing C gives you direct control over memory and OS APIs, but it is easy to forget a `free()`, touch freed data, or let an integer silently wrap around on overflow.

Fairy C is an experimental systems programming language that keeps C-like native execution without garbage collection while letting the compiler catch ownership, borrowing, and arithmetic mistakes early.

## Key Ideas in the Language (Language 23 / Opt-in 24)

- **Resources know how to clean themselves up**: Types holding handles or buffers can be declared as `resource` with a `drop { ... }` block. When a live resource leaves scope, the compiler schedules cleanup automatically.
- **Move vs. borrow (`view` and `edit`)**: Transfer ownership explicitly with `move`, or lend read-only (`view T`) / exclusive mutable (`edit T`) access while the compiler checks for overlapping conflicts.
- **Checked integer math**: Integer overflow and division by zero trap cleanly instead of wrapping silently.
- **Explicit errors and `@effects(...)` tags**: Fallible functions declare `-> T fails E` and use `try`/`catch`. Functions that touch the console, filesystem, clock, or network list those effects in `@effects(...)`. Opt-in language 24 (`--template v4`) also adds `[execution]` contracts and `alloc`, `wait`, `device`, and `submit` cost bounds inspected with `fairyc effects --json`.
- **Direct C interop**: `@repr(C)` structs and `extern C` declarations (with explicit pointer ownership contracts) let Fairy C call existing C libraries and Win32 APIs directly.

## Where It Fits Today

Fairy C is well suited for small native CLI tools, C ABI wrappers, and focused Win32 utilities.

Because the compiler is a **Stage 0 prototype (`v4.43.0`)**, stick to the stable workspace commands (`new`, `check`, `lock`, `prepare`, `effects`, `build`, `run`, `test`, `bind`, `ffi-check`, `build-lib`, `migrate`, `explain`, `doctor`, `targets`) and treat `fairyc experimental ...` subcommands as internal compiler-development tools. Formal target conformance (`fairyc targets` currently shows `supported: no`) and a full standard library are still in progress.

## How Does It Compare to C++ and Rust?

If you are coming from another systems language, here is the quick mental model:

- **Compared to C++**: Fairy C drops `#include` headers, preprocessor macros, exceptions, class inheritance, and operator overloading. It uses path-based `use` imports, `fails`/`try`/`catch` error handling, explicit `resource drop` blocks, compile-time `view`/`edit` borrow checks, and checked integer/bounds arithmetic instead of silent wraparound or undefined behavior.
- **Compared to Rust**: Fairy C aims for a smaller, C-adjacent surface compiled through a host C11 toolchain (plus an LLVM backend on selected Linux targets). Current Stage 0 has no traits, macros, `async`, or explicit `'a` lifetime annotations in user code. Instead of a general `Drop` trait on arbitrary structs, Fairy C separates plain copyable `struct` values from move-only `resource` types with explicit `drop { ... }` blocks, and tracks I/O capabilities with `@effects(...)`.
- **Maturity**: Unlike C++ and Rust, which are mature production ecosystems, Fairy C is still an experimental **Stage 0 prototype** with a small standard library and narrow target scope.

## Fairy C vs. Brownie C

| Aspect | Fairy C (`.fy`) | Brownie C (`.brc`) |
| --- | --- | --- |
| Purpose | Standalone native programs and libraries | Embedded rule and byte checks inside a host |
| Execution | Compiled via C11 or selected Linux LLVM backend | Run inside a bounded bytecode VM |
| OS & C access | Direct `extern C` and stdlib I/O | No arbitrary C calls, files, or network access |
| Budgeting | Normal native OS execution | Bounded by an instruction `--fuel` budget |
