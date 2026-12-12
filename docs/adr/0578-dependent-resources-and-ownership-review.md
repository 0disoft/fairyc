# ADR 0578 – Dependent resources and ownership review

Fairy C 1.1 extends the Go compiler's language 21 contracts in
[ADR 0577](0577-language-21-ownership-and-explicit-locks.md). Existing
unannotated factories keep their semantics. No SDK, runtime, lock, manifest
or public C ABI version changes.

## Dependent factories

See [ADR 0583](0583-dependent-cleanup-and-editor-ownership.md) for the 1.7 extensions to local aliases and early cleanup.

A non-generic free function can declare one `@depends_on(parent)`. The
named input must be an immutable shared reference to a resource. The
result must be a resource or a Result with a resource success payload and
a non-resource error. The factory asserts the relationship. The compiler
enforces the caller's lifetime obligation without inferring foreign behavior.

Bind the result directly with `let`, using `?` for a Result. Supply
`ref owner` on a live local or forward an immutable shared parameter.
Local reference aliases, mutable child bindings and nested acquisitions in
other expressions are excluded. The child's binding cannot move, escape
or be passed by value. Use a shared reference to access it. End its lexical
scope to release it. Until then, moving, assigning or mutably borrowing
the parent is rejected, including after the child's last read. Existing
reverse-order cleanup handles early returns and propagation. Raw aliases
and C-side lifetimes remain the responsibility of the adapter.

The public v6 origin slot stores `DependsOn(n)`, with a zero-based parameter
index. The ordinary interface and dependent cache keys change when this
relationship changes. The existing C calling convention stays intact.

## Review tools

Both commands read and check workspaces without writing a lock or running C.

* `fairyc ownership-diff <baseline-directory> <candidate-directory>` compares
  ordinary public functions and foreign declarations in all root-reachable
  local packages. Identity uses package UID, features, module and function.
  JSON `fairyc.ownership-diff/v1` lists ordered changes with symbol, field,
  before and after. An empty field means absent. Exit 1 flags any ownership
  or return-origin change, including additions and removals. Exit 0 means
  no such changes. Different root identities, public function templates,
  invalid workspaces and ambiguous projections fail with exit 7. Keep
  `abi-diff` for binary interface comparisons.
* `fairyc ffi-wrap <module>` writes a C11 header for the selected root
  module's pointer declarations, including private adapters. It admits
  i32 status returns, i32 values, mutable i32 pointers and mutable opaque
  handles with one or two pointer levels. Scalar-only declarations are
  omitted. Unchecked and retained pointer contracts are rejected. Review
  the generated header alongside the actual C declarations. Passing
  `--check <header>` compares bytes and exits 1 on drift without writing.
  Generation does not inspect an external library or certify its behavior.

Initialize owned output slots to NULL. Pass the address of an owning
handle to consuming helpers. They clear the slot unconditionally for
consume, or only on zero status for consume_success. A missing or occupied
output slot, missing consuming handle, or a non-null success-only output
on failure triggers abort. Inputs must refer to distinct valid storage.
See the [SQLite probe](../../examples/sqlite_resource/native/wrapper_probe.c).

To roll back, restore the source and lock together, remove generated
helpers from the C consumer and use the 1.0 toolchain. Keep child use
entirely inside a parent borrow when removing the lifetime annotation.
