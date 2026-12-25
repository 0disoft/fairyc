---
title: Ownership, Borrows, and Resources
description: Understand Copy vs move, view/edit borrows, resource drop blocks, region arenas, @effects, and unsafe pointers in Fairy C language 23.
---

This chapter covers Fairy C's defining ideas: preventing use-after-free and forgotten cleanup calls at compile time, while still letting you drop down to `unsafe` and C pointers when talking to the OS.

## 1. Copy vs `move`

Small inert values (`i32`, `bool`, plain `struct`s) copy automatically when assigned or passed to a function.

Values declared as a `resource`, however, represent unique ownership (such as an open file handle or allocated buffer). In name-first syntax (language 22+), pass a named resource with explicit `move name` to transfer ownership—using the original variable afterward is rejected (`E1101`).

## 2. Borrowing with `view` and `edit`

To let another function read or modify data without giving away ownership, borrow it:

- **`view T` (shared borrow)**: Multiple readers may coexist.
- **`edit T` (exclusive borrow)**: Only one mutable borrower can be active at a time.

```fairyc
read_num(n: view i32) -> i32 {
    return *n
}

add_ten(n: edit i32) {
    *n += 10
}

main() -> i32 {
    var score: i32 = 67
    add_ten(edit score)
    return read_num(view score)   // 77
}
```

Read or update a scalar borrow via `*n`. Functions that return a borrowed reference must declare `from parameter` to tie it back to an input parameter's origin—returning a reference to a local variable is rejected so dangling pointers cannot happen.

## 3. Automatic Cleanup: `resource` and `drop`

Instead of pairing every `CreateFile` or `malloc` manually across every early `return`, attach one `drop { ... }` block to a `resource` (its receiver is `self`):

```fairyc
resource Buffer {
    data: *u8

    drop {
        // Runs automatically on scope exit, break, continue, or return
    }
}
```

- Resource fields stay private outside the defining module, keeping raw handles encapsulated behind safe factory and method APIs.
- If the teardown work itself performs an effect, declare `@effects(...)` on the resource; callers that own the resource must declare those effects (`E7102`).
- Dependent child resources can declare `@depends_on(a, b)` so they are always closed before their owners.

## 4. `region`: Bulk Arena Scopes

When allocating many short-lived buffers that all share one lifetime, use a `region` block:

```fairyc
use std.alloc

use_scratch(arena: alloc.Arena) -> i32 {
    var mutable_arena := move arena
    region scratch in edit mutable_arena {
        // Temporary allocations inside scratch reset together at block exit
    }
    return 0
}
```

## 5. `@effects(...)`: Explicit External Authority

Functions touching external I/O or host resources declare `@effects(...)`:

```fairyc
@effects(console)
greet() {
    // Allowed to call console functions
}
```

Common names include `console`, `filesystem`, `environment`, `process`, `network`, `clock`, and `random`. Any caller invoking an `@effects(...)` function—or dropping a resource whose `drop` requires effects—must include those effects too (`E7102`). Opt-in language 24 (`--template v4`) adds four cost bounds (`alloc`, `wait`, `device`, `submit`) and `[execution]` entry profiles (`frame.update`, `frame.submit`, `kernel.irq`), checked via `fairyc effects --json --trace` (`E7103`).

## 6. `unsafe` and Raw Pointers (`*T` / `*const T`)

When calling Win32 or C functions (`extern C`), use `*T`, `*const T`, and an `unsafe` function or `unsafe { ... }` block:

```fairyc
extern C c_free(p: consume *void)
```

- Language 22+ `extern C` declarations annotate each raw pointer parameter with an ownership contract (`borrow`, `consume`, `retain`, `out owned`) or mark the boundary `@ffi_unchecked`. Language 23 adds `@ffi_release` on acquiring foreign declarations to tighten public C ownership boundaries.
- `unsafe` only unlocks raw pointer casts, dereferences, and foreign calls—it does **not** bypass `@effects(...)` checking.
- The `null` literal may be used only to initialize or compare (`p == null`, `p != null`) raw pointers—never safe `view T` or `edit T` borrows.

---

- Previous: [Arrays, Slices, and Views](../arrays-and-slices/)
- Next: [Modules, Packages, and std](../modules-and-projects/)
