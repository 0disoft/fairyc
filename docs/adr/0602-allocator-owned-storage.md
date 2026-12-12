# ADR 0602 – Allocator-owned storage

Fairy C v1.27.0 adds the optional native SDK module
[`std::allocator`](../../internal/sdkstdlib/sources/optional/std/allocator.fy).
The existing `std::alloc::Arena`, `std::bytes::Buffer` and `std::vec::Vec<T>`
retain their layouts, default allocation policies and lock digests. The new
module owns distinct Buffer and Vec types with an allocator dependency.
The following example exits with status 42.

```c
module main;
import std::allocator as alloc;

fn Result<i32, u32> run() {
    let pool = alloc::fixed_pool(64, 2)?;
    var buffer = alloc::create_in(ref pool, 16)?;
    var values = alloc::empty_in<i32>(ref pool);
    mem::fill(alloc::view_mut(ref mut buffer), 7);
    assert(alloc::push<i32>(ref mut values, 42).is_ok);
    assert(alloc::view(ref buffer)[0] == 7);
    assert(*alloc::at<i32>(ref values, 0) == 42);
    return .ok(42);
}

fn i32 main() {
    return switch (run()) {
        case .ok(value): { value }
        case .err(_): { 1 }
    };
}
```

## Policies

All factories return `Result<Allocator, u32>`. Creation failure returns
status 1, including invalid sizes and overflow. Size and count parameters
are `usize`. All built-in control blocks use heap storage. Bounded policies
preallocate the backing bytes. Limits exclude metadata and slot padding.

| Factory | Allocation and release |
|---|---|
| `system()` | Use the target SystemHeap for each nonempty block. |
| `fixed_buffer(bytes)` | One reusable block up to the given size. |
| `bump(bytes)` | Align each allocation and advance a cursor. Grow the tail in place when possible. Release the entire region at cleanup or rewind it with `reset(ref mut owner)`. |
| `fixed_pool(slot_bytes, slots)` | Each nonempty child occupies one naturally aligned slot. Freeing the block returns the slot for reuse. |
| `unsafe { custom(hooks) }` | Copy a native callback table for user-defined storage. |

Bounded sizes and slot counts must be positive. All policies reject
unsupported alignments. The implementation is single-threaded. A shared
Fairy borrow permits separate children to allocate through the stable
native control block. It gives no direct access to the allocation cursor.
Reset returns 0 for an idle bump allocator and 4 otherwise.

## Ownership and failures

This extends [ADR 0593](0593-loop-ownership-and-dependent-factories.md).
Bind a dependent result directly with `let` or `var`. Propagate fallible
construction with `?`. A mutable child permits exclusive borrows of its
contents. Its binding cannot be replaced, moved or returned. The owner
cannot be moved, reassigned or exclusively borrowed until all children
are cleaned up. Existing reverse cleanup also runs on propagation.
A child view must end before resizing the child.

- `create_in(ref owner, size)?` creates a zeroed Buffer. `view` and
  `view_mut` borrow its bytes. `resize` preserves the common prefix and
  zeroes new bytes. Size zero releases the backing allocation.
- `empty_in<T>(ref owner)` creates a Vec without allocating. Use
  `len<T>`, `capacity<T>`, `reserve<T>`, `push<T>`, `at<T>` and `pop<T>`.
  Reservation checks byte multiplication before allocating. Growth can
  retry an exact fit after a larger reservation fails. A failed push
  returns the original element. Remaining elements drop in reverse order.
- Failed resize or reserve leaves existing bytes and ownership unchanged.
  Status 1 means insufficient storage, 2 means size overflow, 4 means
  invalid input. A zero-length child still retains its owner dependency.

## Native callback contract

Use [allocator_v1.h](../../internal/cstdlib/allocator_v1.h) from the same
release. Supply a valid pointer to a `struct fy_allocator_hooks_v1` via
an unsafe C adapter. The table is copied. Its context and executable
callbacks must stay valid until destruction. On successful creation the
allocator assumes responsibility for calling the optional `destroy`
callback once after its last child. On failure the caller retains it.

The required resize callback accepts context, old pointer, old and new
byte counts and alignment. A null old pointer requests allocation. A
successful resize transfers ownership, preserves the common prefix and
provides exclusive aligned storage. A nonzero request returning null
leaves the old block intact. A zero request must free and return null.
The callback must not unwind, reenter the allocator, invalidate other
blocks or expose aliases. Fairy cannot verify these native obligations.

## Compatibility

Importing the module selects one of four additional SDK 2.0.0 source
bundles. Run `fairyc prepare --all` after changing imports. Historical SDK
reports and prior bundles remain unchanged. Native storage uses the
authenticated SDK storage path. The interpreter cannot invoke the C
callbacks. Linux AMD64 is the verified target. To roll back, remove
allocator imports and usages, restore the prior lock and rebuild with
v1.26. There is no public layout or serialization contract for the handles.
