---
title: Variables, Types, and Operators
description: Learn := and var bindings, compile-time const, scalar and view types, literals, checked arithmetic, and explicit as casts in Fairy C language 23.
---

Language 23 (sharing the name-first syntax introduced in language 22) uses **name-first declarations**. Statements end at a newline, a closing brace (`}`), or EOF—there are no semicolons. Lines may continue after a binary operator.

## 1. Immutable Bindings (`:=`), Mutable Variables (`var`), and `const`

Use `:=` (or `name: T = value`) for bindings you do not reassign, and `var` for mutable variables.

```fairyc
limit: i32 = 100          // cannot be reassigned later
var count: i32 = 0        // can be updated with count = 1
auto_inferred := 77       // type can be omitted when clear from the value
```

- **Initialization is required**: Declaring a variable without a value is rejected, eliminating uninitialized-read bugs.
- **No shadowing**: A local cannot shadow another visible local in the same scope.
- **Immutability only locks rebinding**: You can still transfer (`move`) ownership of a `resource` bound without `var`.

For module-level compile-time constants and functions, use `const`, and verify compile-time invariants with `static_assert(...)`:

```fairyc
const square(n: i32) -> i32 {
    return n * n
}

const MAX_RETRY: i32 = square(2) + 3
static_assert(MAX_RETRY == 7)
```

Comments support `//` line comments, `///` doc comments, and nested `/* ... */` block comments.

## 2. Core Types and Literals

| Category | Type Names | Notes |
| --- | --- | --- |
| Signed integers | `i8`, `i16`, `i32`, `i64`, `isize` | `i32` for general integers, `i64` for 64-bit |
| Unsigned integers | `u8`, `u16`, `u32`, `u64`, `usize` | `u8` for bytes, `usize` for array indexes and lengths |
| Boolean | `bool` | `true`, `false` (never mixed with integers) |
| Floating point | `f32`, `f64` | Binary32 (`f32`) arithmetic and checked conversions (`v3.12`–`v3.14`), `@repr(C)` fields, and vector/kernel paths |
| C ABI scalars | `c.int`, `c.uint`, `c.size_t`, ... | Used when binding `extern C` functions |
| Text & byte views | `view str`, `view CStr`, `view []u8` | UTF-8 strings, NUL-terminated C strings, byte slices |

Literals support numeric separators (`_`), hex (`0x`), binary (`0b`), and three string/byte forms:

```fairyc
million: i32 = 1_000_000
mask: u32 = 0xff_00_aa
bits: u8 = 0b1010_0101

text: view str = "Hello Fairy" // UTF-8 string view
raw: view []u8 = b"PK\x03\x04"  // byte slice literal
title: view CStr = c"Window"   // NUL-terminated C string view
```

Stage 0 does not have character literals (`'a'`) or numeric suffixes (`10u32`). Types come from explicit annotations or contextual expectation.

## 3. Operators and Checked Arithmetic

Standard arithmetic (`+`, `-`, `*`, `/`, `%`), bitwise operators (`~`, `&`, `|`, `^`, `<<`, `>>`), and compound assignments (`+=`, `-=`, `*=`, `/=`, `%=`, `<<=`, `>>=`, `&=`, `^=`, `|=`) are built in. (`++`, `--`, and `? :` do not exist.)

```fairyc
var x: u8 = 250
x += 10 // Unlike C wrapping silently to 4, execution traps immediately!
```

- **Overflow and divide-by-zero trap**: Arithmetic overflow, unsigned underflow, dividing by zero, and out-of-range shifts stop safely instead of corrupting values.
- **No chained comparisons**: Write `(0 < x) && (x < 10)` instead of `0 < x < 10` (`E0009`).
- **Conditions require `bool`**: You cannot write `if count`; always write an explicit comparison such as `if count != 0`.

## 4. Explicit Type Casts (`as`)

Different integer types never mix implicitly. Use `as` for explicit, value-preserving widening conversions:

```fairyc
byte_val: u8 = 40
a: i32 = byte_val as i32      // u8 -> i32
b: u32 = byte_val as u32      // u8 -> u32
c: usize = b as usize         // u32 -> usize
```

Safe `as` currently covers widening pairs that never lose data (`u8 -> i32/u32/usize`, `u32 -> usize`, plus `i32 <-> c.int` on 32-bit `c.int` targets). Narrowing or sign-changing conversions (such as `usize -> i32`) use explicit fallible helpers in `std.num`.

---

Next: [Functions and Control Flow](../control-flow-and-functions/)
