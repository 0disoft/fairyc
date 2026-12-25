---
title: Arrays, Slices, and Views
description: Learn fixed arrays [N]T, slice views view []T / edit []T, range slicing, and str/[]u8/CStr differences in Fairy C language 23.
---

Systems code works constantly with contiguous memory blocks. Fairy C separates **fixed-size arrays** (whose length is known at compile time) from **slice views** (which borrow a range of memory without copying it).

## 1. Fixed Arrays (`[N]T`)

In name-first syntax (language 22+), write array types as `[Length]ElementType` (Stage 0 supports lengths from `1` to `4096`):

```fairyc
scores: [3]i32 = [10, 20, 30]
var buffer: [16]u8 = [0 repeat 16]   // repeat 0 sixteen times

len: usize = scores.len              // 3 (usize)
first: i32 = scores[0]
buffer[1] = 65                       // mutable because buffer is var
buffer[1] += 1                       // 66
```

- **Indexes have type `usize`**: Integer literals like `0` automatically take `usize` in index position.
- **Bounds checks always run**: Reading or writing at an index `>= len` traps immediately with `bounds` instead of reading garbage memory.

Non-`@repr(C)` structs can also embed inline bounded arrays as fields:

```fairyc
struct Packet {
    bytes: [8]u8
    length: usize
}
```

## 2. Slice Views (`view []T`, `edit []T`)

Passing a whole fixed array by value copies its elements. When you just want to inspect or mutate elements in place, borrow a slice view instead:

```fairyc
first_byte(data: view []u8) -> u8 {
    if data.is_empty { return 0 }
    return data[0]
}

clear_head(data: edit []u8) {
    if data.len > 0 {
        data[0] = 0
    }
}

demo() -> u8 {
    var data: [4]u8 = [70, 97, 105, 114]
    clear_head(edit data)
    return first_byte(view data)
}
```

- **`view []T`**: Read-only view supporting `.len`, `.is_empty`, and checked `data[index]` reads.
- **`edit []T`**: Exclusive mutable view allowing element writes when the underlying storage is `var`.

### Range Slicing (`arr[start..end]`)

Slice a `view []u8` view (or borrow a range directly from a named array) using half-open `start..end` ranges:

```fairyc
full: view []u8 = b"Fairy C"
head: view []u8 = full[0..5]   // b"Fairy"
tail: view []u8 = full[6..]    // b"C"
all: view []u8 = full[..]      // entire view
```

Invalid ranges (`start > end` or `end > len`) trap immediately with `bounds`.

## 3. String and Byte Literals Compared

| Literal | Type | Purpose |
| --- | --- | --- |
| `"Fairy"` | `view str` | Validated UTF-8 text view; exposes byte `.len` and `.is_empty` |
| `b"Fairy\xff"` | `view []u8` | Raw byte slice; supports indexing `b[0]` and slicing `b[1..3]` |
| `c"Fairy"` | `view CStr` | Guaranteed NUL-terminated (`\0`) view for C APIs |

`view str` prevents direct byte indexing `s[0]` so valid UTF-8 boundaries are not accidentally split. When you need raw bytes, convert explicitly with `text.as_bytes(s)` (`use std.text`).

---

- Previous: [Structs, Enums, and Switch](../structs-enums-and-errors/)
- Next: [Ownership, Borrows, and Resources](../memory-and-resources/)
