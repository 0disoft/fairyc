---
title: Functions and Control Flow
description: Learn function declarations, generics, if-expressions, unified for loops, and defer in Fairy C language 23.
---

Now that variables and operators are clear, let's look at functions and control flow in language 23 (same name-first syntax as language 22). Functions use `name(params) -> ReturnType`, and all loops share the `for` keyword.

## 1. Functions

Omitting the `-> ReturnType` clause declares a function with no return value (equivalent to `void`).

```fairyc
clamp(value: i32, minimum: i32, maximum: i32) -> i32 {
    if value < minimum { return minimum }
    if value > maximum { return maximum }
    return value
}

log_step() {
    // functions without a return type may omit return
}
```

Unlike Rust, **value-returning functions do not implicitly return their final expression**. Always write `return value`.

### `@inline` Function Hint

Non-generic helper functions can carry `@inline` to permit inline expansion:

```fairyc
@inline
export combine(a: i32, b: i32) -> i32 {
    return a + b
}
```

## 2. Generic Functions (`[T]`)

Functions can declare type parameters in `[T]` and specify concrete type arguments at call sites with `@[i32]`:

```fairyc
pick_first[T](first: T, second: T) -> T {
    return first
}

demo_generic() -> i32 {
    return pick_first@[i32](77, 0)
}
```

- Type arguments are specialized at compile time.
- Language 23/22 also support generic `struct Box[T]`, `resource Box[T]`, and constant dimension parameters (`[const N: usize]`).
- Note: The narrow value-capturing `fn i32(i32)` closures from language 20/21 are not fully covered in the name-first surface.

## 3. `if / else` as Expressions

Parentheses around `if` conditions are optional in name-first syntax (language 22+). When each branch ends with a value expression, `if` evaluates directly to a value:

```fairyc
score: i32 = 85
grade: i32 = if score >= 90 {
    1
} else if score >= 80 {
    2
} else {
    3
}
```

All branches must produce the exact same type.

## 4. Unified `for` Loops

Language 23/22 use `for` for conditional loops, half-open range loops, and collection iteration:

```fairyc
// Conditional loop (replaces while)
var n: i32 = 0
for n < 5 {
    n += 1
}

// Half-open range loop (0 <= i < 10, i is usize)
var sum: usize = 0
for i in 0..10 {
    if i == 3 { continue }
    if i == 8 { break }
    sum += i
}

// Array or view iteration (copies each element)
items: [4]i32 = [10, 20, 30, 40]
var total: i32 = 0
for item in items {
    total += item
}
```

- Range loops capture both `usize` bounds once in left-to-right order.
- Write `for { ... }` for an unconditional loop.
- Collection loops require a named indexable array or `view` and copy the indexed element.

## 5. `assert`, `defer`, and `source_location()`

- **`assert(cond)`**: Traps immediately if `cond` is false.
- **`defer call(...)`**: Schedules an internal void call (with scalar arguments evaluated at registration time) to run right before leaving the current block—prior to implicit resource `drop` or region resets.
- **`source_location()`**: Built-in zero-argument intrinsic returning `"path:line:col@offset"` as `view str`.

---

- Previous: [Variables, Types, and Operators](../basics/)
- Next: [Structs, Enums, and Switch](../structs-enums-and-errors/)
