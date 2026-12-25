---
title: First Program
description: Create your first Fairy C (language 23) package, read the generated code, and run checks, locks, tests, and native builds.
---

Let's create a starter Fairy C package, read the generated files line by line, and run it. Default console starters use **`fairyc-language/23` (SDK `2.2.0`)**, which keeps the language 22 syntax and tightens public C ownership boundaries.

## 1. Create a New Package

Pick an empty directory outside the compiler repository and run `fairyc new` with a unique `--uid`:

```powershell
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
```

This generates five files: `fairy.toml`, `src/main.fy`, `tests/main.fy`, `.gitignore`, and `README.md`.

Look at `fairy.toml`:

```toml
schema = "fairyc.manifest/v1"

[package]
uid = "example.hello-fairy"
name = "hello-fairy"
version = "0.1.0"
language = "fairyc-language/23"
source = "src"
```

And look at `src/main.fy`. Language 23 (same name-first syntax as language 22) omits `module` headers and trailing semicolons:

```fairyc
export answer() -> i32 {
    return 77
}

main() -> i32 {
    return answer() - 77
}
```

A quick breakdown:

- `export answer() -> i32` places the return type after `->`, and `export` lets other modules (such as `tests/main.fy`) call it.
- `main() -> i32` is the entry point. Whatever `i32` it returns becomes the process exit code (`77 - 77` returns `0`).

> Legacy language 21 projects (`--template v1`) still use `module main;`, `pub fn i32 answer()`, and semicolons. Use `--template v2` for language 22 and `--template v4` for opt-in language 24 execution contracts; new console packages default to language 23 (`v3`).

## 2. Check Syntax, Types, and Lock Explicitly

```powershell
fairyc check
```

Expected output:

```text
check ok: 1 instance(s), 1 source file(s), 2 MIR function(s), lock unlocked
```

`fairyc check` does not write or update `fairy.lock`. Create or refresh `fairy.lock` explicitly with `fairyc lock`, and then pass `--locked` so future runs verify the manifest and sources have not drifted:

```powershell
fairyc lock
fairyc check --locked
```

## 3. Run the Starter Test

`tests/main.fy` already includes a starter test. To add more tests later, mark functions with `@test`:

```fairyc
use main as app

@test
answer_is_77() {
    assert(app.answer() == 77)
}
```

Run it with:

```powershell
fairyc test --locked
```

Expected output:

```text
test tests::main::answer_is_77 ... ok
test result: ok. 1 passed; 0 failed; lock verified
```

Pass `--native` (`fairyc test --native --locked`) if you want tests compiled into native binaries instead of run in the interpreter.

## 4. Prepare, Run, and Build Natively

On Linux AMD64 GCC and Windows AMD64 MSVC (Visual Studio 2022 17.11 or later), prepare native build and run locks before using `--locked` with `run` or `build`:

```powershell
fairyc prepare --all
```

Compile and run a temporary native binary:

```powershell
fairyc run --locked
```

Since `main()` returns `0`, the process finishes cleanly with exit status `0`. To keep the compiled executable at `build/hello-fairy.exe` (Windows) or `build/hello-fairy` (Linux):

```powershell
fairyc build --release --locked
```

## Common Beginner Gotchas

- **Forgetting `--uid` in `fairyc new`**: `--uid` is required and needs at least two lowercase dot-separated kebab segments (like `example.hello-fairy`).
- **Uppercase letters in `name` or `uid`**: Manifest validation allows lowercase kebab-case only.
- **Running `--locked` before locking or right after editing `fairy.toml`**: Run `fairyc lock` (and `fairyc prepare --all` before locked native `build`/`run`) because `fairyc check` does not update `fairy.lock`.
- **Exit code `6` on `build` or `run`**: Your host C compiler (MSVC + Windows SDK on Windows, or `gcc`/`clang` on Linux) was not found or failed to link. Run `fairyc doctor` to check toolchain discovery.
