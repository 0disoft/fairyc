---
title: Modules, Packages, and std
description: Learn path-based modules, use imports, export visibility, fairy.toml workspaces, and the SDK 2.2.0 std modules in Fairy C language 23.
---

Once you split code across multiple files or bring in libraries, you will use Fairy C's module and package system. There are no header files (`#include`) or C preprocessor macros.

## 1. File Paths Match Module Names

Name-first syntax (language 22+) omits explicit `module` declarations. The file path under `source = "src"` defines its module name (`src/app/math.fy` -> `app.math`):

```fairyc
export add(a: i32, b: i32) -> i32 {
    return a + b
}
```

Only items marked `export` are visible to other modules.

## 2. `use` Imports

Imports appear at the top of the file. When `as alias` is omitted, the final segment becomes the default alias (`use std.io` -> `io`). The aliases `mem`, `mmio`, `cpu`, `simd`, and `atomic` are reserved.

```fairyc
use app.math as math
use std.io

@effects(console)
main() -> i32 {
    v := math.add(70, 7)
    _ := io.write_i32(v) catch err {
        return 1
    }
    return 0
}
```

Wildcard imports and circular module dependencies are disallowed.

## 3. `fairy.toml`, Workspaces, and `fairy.lock`

Define packages and direct dependencies in `fairy.toml`:

```toml
schema = "fairyc.manifest/v1"

[package]
uid = "example.my-app"
name = "my-app"
version = "0.1.0"
language = "fairyc-language/23"
source = "src"

[workspace]
members = ["libs/answer"]

[dependencies.answer]
path = "libs/answer"
version = "0.1.0"
features = []
```

- A root `[workspace]` section lets you manage multiple packages together (`examples/workspace_quickstart` shows this layout).
- `fairyc check` never modifies `fairy.lock`. Run **`fairyc lock`** explicitly to create or update the lockfile, then pass `--locked` to enforce it.
- On Linux AMD64 GCC and Windows AMD64 MSVC, run `fairyc prepare --all` before locked native `build` or `run`.
- Windows targets using extra linker settings pair with `fairy.windows.json`.

## 4. Bundled `std.*` Modules (SDK `2.2.0`)

Language 23 (`SDK 2.2.0`) ships name-first standard modules:

| Module | Purpose | Example Functions / Types |
| --- | --- | --- |
| `std.io` | Console I/O (`@effects(console)`) | `write`, `write_i32`, `write_i64`, `write_u32`, `write_bytes`, `write_stderr` |
| `std.text` | UTF-8 strings & `CString` helpers | `validate_utf8`, `copy`, `append`, `as_bytes`, `from_buffer`, `into_buffer` |
| `std.bytes` | Byte `Buffer` and slice helpers | `empty`, `with_capacity`, `copy`, `len`, `equal`, `compare`, `decode_lower_hex` |
| `std.fs` | Filesystem operations (`@effects(filesystem)`) | `open_read_utf8`, `create_truncate_utf8`, `File`, `FileError` |
| `std.num` | Checked parsing & narrowing casts | `parse_i64_decimal`, `format_i64_decimal`, `u8_from_i64`, `usize_from_i64`, `i64_from_usize` |
| `std.process` | Process arguments | `arg_count`, `arg` |
| `std.alloc` | Explicit arena allocator interface | `Arena`, `create`, `error_status` |

Optional import-selected modules in SDK `2.2.0` include `std.vec`, `std.json`, `std.allocator`, `std.memory`, `std.search`, `std.numeric`, `std.simd`, `std.matcher`, `std.scratch`, and `std.engine`.

---

- Previous: [Ownership, Borrows, and Resources](../memory-and-resources/)
- Next: [C Interop and Win32](../../examples/c-interop-and-win32/)
