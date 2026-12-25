---
title: Structs, Enums, and Switch
description: Learn Fairy C language 23 structs, enums, exhaustive switch matching, result[T, E], and fails/try/catch error propagation.
---

Once programs grow past a few integers, you will want to group fields together and model multiple outcomes cleanly. Fairy C combines `struct`, `enum`, exhaustive `switch`, and `result[T, E]` / `fails` / `try`.

## 1. Structs

Define a plain record with `struct`. Add `export` to types and fields you want accessible outside the defining module:

```fairyc
export struct Point {
    export x: i32
    export y: i32
}

demo() -> i32 {
    p := Point { x: 10, y: 32 }
    return p.x + p.y
}
```

Supply fields in declaration order using `field: value`.

## 2. Enums and C-Compatible Enums

Use `enum` to represent mutually exclusive variants, optionally carrying named inert payload fields:

```fairyc
enum ParseError {
    Empty
    InvalidByte {
        offset: u8
        byte: u8
    }
}
```

When the expected type is known from context, construct variants starting with a dot: `.Empty` or `.InvalidByte { offset: 2, byte: 255 }`.

For plain C-layout integer enums inside `@repr(C)` records, annotate the backing C integer type:

```fairyc
@repr(c.uint)
enum Status {
    Ready
    Busy
}
```

## 3. Exhaustive `switch` Matching

`switch` forces you to cover every variant explicitly. There is no implicit C-style fallthrough between cases.

```fairyc
code_of(err: ParseError) -> i32 {
    return switch (err) {
        case .Empty: { 1 }
        case .InvalidByte { offset: pos, byte: _ }: {
            (pos as i32) + 10
        }
    }
}
```

- Every `case` requires a `{ ... }` block.
- Unused fields can be ignored with `_`, and leaving a final expression lets the `switch` itself return a value.

## 4. `result[T, E]`, `fails`, `try`, and `catch`

In name-first syntax (language 22+), fallible functions declare `-> T fails E`. Inside the body, `return value` constructs `.ok(value)` and `fail error` constructs `.err(error)`:

```fairyc
add_one(input: result[i32, ParseError]) -> i32 fails ParseError {
    n := try input
    return n + 1
}
```

- **`try expr`**: Propagates `.err(...)` immediately to the enclosing function, or unwraps `.ok(...)`.
- **`catch err { ... }`**: Handles an error directly on a binding initializer (`v := fallible() catch err { return 1 }`). The call evaluates once.
- **`option[T]`**: Represents optional values with `.some(value)` or `.none`.

### Handling Ignored Results with `discard`

Ignoring a `result` without handling it is a compile error (`E4101`). If you intentionally want to ignore a `result` (or any function marked `@must_use`), acknowledge it explicitly with `discard`:

```fairyc
discard add_one(.err(.Empty))
```

---

- Previous: [Functions and Control Flow](../control-flow-and-functions/)
- Next: [Arrays, Slices, and Views](../arrays-and-slices/)
