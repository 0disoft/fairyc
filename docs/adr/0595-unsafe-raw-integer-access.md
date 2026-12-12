# ADR 0595 – Native integer access through raw pointers

Fairy C v1.20.0 admits a bounded extension to the existing prefix and
assignment expressions. Language 21, the SDK, C ABI and lock formats stay
unchanged. Earlier compilers reject programs using the new operations.

## Source contract

A named local or parameter of type `ptr T` or `ptr mut T` admits `*p` inside
an unsafe block or unsafe function for exactly `u8`, `i32`, `u32`, `i64` and
`usize`. Only `ptr mut T` permits assignment through the pointer. The
binding can be immutable. Bind a foreign return value to a local before
dereferencing it. A semicolon after a preceding block expression separates
it from a statement beginning with `*`.

```c
module main;

fn i32 main() {
    var i32 value = 40;
    unsafe {
        let ptr mut i32 p = ref mut value as ptr mut i32;
        *p = *p + 1;
        *p += 1;
        assert(*p == 42);
    }
    assert(value == 42);
    return 0;
}
```

The destination address is evaluated once before the right-hand side.
Compound assignment snapshots the old value before the right-hand side
and retains the corresponding integer operation's checks. Access outside
an unsafe boundary reports E5101. A store through a read-only pointer
reports E1008. The compiler rejects known null bindings, unsupported
pointees and temporary receivers. This decision does not admit pointer
arithmetic, retyping, integer addresses, atomic or volatile access.

## Lifetime and aliasing

A raw address neither transfers ownership nor creates a safe reference.
For direct addresses of named locals, the checker records the root through
simple copies and checks the access against live safe loans. Reassignment
can change the root. The checker discards uncertain facts across control flow
and mutable pointer-slot borrows. It does not prove the validity of pointers
returned by foreign code or passed through arbitrary aliases.

The caller must guarantee that the pointer is non-null, live, aligned,
valid for the exact element type and access mode, and compatible with
all other accesses. Reads require initialized storage. The native operation
adds no dynamic pointer checks. Violating these conditions can cause
undefined behavior. Existing move, cleanup and safe loan checks still apply.

## Execution and evidence

MIR uses `raw-load` and `raw-store`. Both require matching source and unsafe
scope evidence, local pointer types and exact element types. The C backend
emits ordinary typed accesses. The interpreter rejects these operations
using the native-only raw address capability. The contract profile continues
to exclude raw operations. Only MIR artifacts containing these accesses use
`fairyc-mir-raw-access/1`. Source builds using these operations need a
v1.20 or newer compiler.
