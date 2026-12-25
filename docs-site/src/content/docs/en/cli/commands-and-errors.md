---
title: CLI Usage and Common Errors
description: Everyday fairyc v4.38.0 commands, exit codes, and quick fixes for common compiler errors.
---

Here is a practical cheat sheet for the stable `fairyc` CLI commands and the compiler errors you are most likely to run into first.

## Everyday Commands

| Command | When to Use It |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | Create a console (`v3` / language 23 by default, `v4` for opt-in language 24, `v2` for language 22, `v1` for language 21) or Win32 desktop package |
| `fairyc check [--locked] [--cache]` | Fast syntax, type, borrow, and effect check without modifying `fairy.lock` |
| `fairyc effects --json [--trace]` | Inspect language 24 execution contract costs (`alloc`, `wait`, `device`, `submit`) and `E7103` traces |
| `fairyc lock [--native]` | Explicitly record source and optional native inputs in `fairy.lock` |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | Prepare native build, run, or Linux host-library locks on Linux AMD64 GCC and Windows AMD64 MSVC |
| `fairyc build [--release] [--locked] [--cache] [--explain-cache[=v2]]` | Produce a native executable under `build/` (`--release` optimizes) |
| `fairyc run [--release] [--locked] [-- <args...>]` | Compile and run a temporary binary with stdin and trailing arguments forwarded |
| `fairyc test [--native] [--release] [--locked]` | Run `tests/` in the interpreter or as isolated native binaries (`--native`) |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | Check formatting or preview automated fixes |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | Inspect C headers, verify target-aware ABI bindings, and suggest handle contracts |
| `fairyc ffi-check <module> --header <header>` / `fairyc ffi-wrap <module> [--results]` | Check C adapter declarations and ownership reports, or generate C11 helpers |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | Build a C-consumable static library archive and generated header (or `--host-library --locked [--release] --output <build/library.so>` on Linux GNU AMD64) |
| `fairyc package [--locked] [--json]` | Build a release Win32 desktop project and validate an unsigned local ZIP under `dist/` |
| `fairyc ownership-diff --contracts <dir> [cand]` / `--callers` / `<before> <after>` | Review language 23 `v7` contracts, caller compatibility, or workspace diffs |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | Preview and apply review-bound language 24 migrations (also supports `--from 2 --to 3` and `--plan`) |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `package-bundle --v2 [--mixed-modules]` | Inspect dispatch/reuse reports or exchange verified package/module bundles |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | Build experimental browser Wasm libraries (plus `--plan --frame-contract --frame-buffer-v2`), TypeScript bindings, and link caching |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | Inspect bundled language 23 metadata and standalone examples offline |
| `fairyc doctor [--workspace --json]` / `fairyc targets` | Inspect host C toolchain, cache, offline readiness, and target support |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | Read details on a diagnostic code or trace ownership paths |

Stick to these stable commands—`fairyc experimental ...` subcommands are internal tools for compiler development.

## Exit Codes at a Glance

- **`0`**: Success (`run` also forwards your `main()`'s non-zero return value if it doesn't trap)
- **`2`**: Wrong CLI flags or invocation syntax
- **`3`**: Compile error in your `.fy` source or manifest
- **`5`**: Runtime trap (integer overflow, division by zero, failed `assert`)
- **`6`**: Host C compiler / linker not found or failed
- **`7`**: `fairy.toml` / `fairy.lock` mismatch (run `fairyc lock` or `fairyc prepare --all`)

## Common Errors and How to Fix Them

Run `fairyc explain <CODE>` for any code you see. Most beginner errors fall into one of these:

1. **`E1001` (uninitialized variable)**: Write `var count: i32 = 0` instead of declaring a local without a value.
2. **`E1006` / `E0009` (mixed integer types or chained comparisons)**: Avoid mixing `usize` and `i32` directly, and write `(0 < x) && (x < 10)` instead of `0 < x < 10`.
3. **`E1101` (use after move)**: You passed a `resource` with `move` and tried to use it again. Borrow with `view` or `edit` if the caller still needs it.
4. **`E2101` (borrow conflict)**: You mutated or moved a variable while a `view` borrow was still used later in the block. Finish using the borrow before mutating.
5. **`E4101` (ignored `result`)**: Handle `result` returns with `switch`, `try`, `catch`, or explicit `discard`.
6. **`E7102` (missing `@effects(...)`)**: Add the callee's effect (like `console` or `filesystem`) to your function's `@effects(...)` attribute.
7. **`E7103` (language 24 execution contract violation)**: A `[execution]` entry reached a disallowed cost (`alloc`, `wait`, `device`, `submit`) or unknown operation. Run `fairyc effects --json --trace` to locate the call or drop path.
