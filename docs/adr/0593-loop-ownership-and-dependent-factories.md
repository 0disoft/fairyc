# ADR 0593 – Loop ownership, dependent factories and checked edits

Fairy C v1.18 extends [FFI witnesses](0592-ownership-path-evidence.md),
[dependent cleanup](0583-dependent-cleanup-and-editor-ownership.md) and
[editor checks](0589-ownership-traces-and-checked-edits.md). Language 21,
the runtime ABI, SDK and lock format remain unchanged.

## FFI obligations

For an outstanding acquisition or cleanup field, a while loop or a scalar
for loop accepts the entry state as its fixed point only when the condition,
every reachable back edge and every break preserve that state. The analysis
keeps the zero-iteration exit. A return or propagating error must discharge
the obligation on that path. Nested jumps refer to the nearest loop.
Scalar counter updates walk their right-hand sides. Unresolved aliases,
writes through arbitrary places and changing loop states remain unsupported.

A binding acquired inside an iteration must transfer before leaving its
scope. A pending obligation on a break or continue produces a missing
path anchored at the jump. The [review schema](../../spec/cli/ownership-review-v1.schema.json)
adds `break` and `continue` to the step kinds. Consumers validating a
closed list of kinds should update that list before reading new reports.
A `then` step at a loop condition denotes entry into the body.

## Single-parent factories

A concrete specialization can name a shared resource parameter. A method
can name its shared receiver with `@depends_on(this)`. The compiler resolves
the receiver in parameter slot zero using the same argument mapping as
other method checks. Direct immutable binding, propagation of fallible
results, and existing owner and escape checks apply at each link. A
grandchild blocks an explicit close of its parent, which in turn protects
the original owner. Multiple parents and mutable receivers are excluded.

The [SQLite index](../../examples/sqlite_index/src/main.fy) binds a
statement through `db.prepare()?`. The database stays alive until the
statement is cleaned up. The factory annotation remains a source promise.

## Versioned quick fixes

For up to four semantic diagnostics confined to the current document,
the server checks at most four candidate insertions. A full overlay
probe must remove the target while preserving the other diagnostics,
including types, effects, names and related spans adjusted for the
insertion. Unsupported, incomplete and mixed-file reports suppress fixes.

Remaining type errors can prevent the compiler from running resource flow.
A second in-memory probe therefore requires one unambiguous insertion
per remaining diagnostic at distinct positions and a clean, verified
workspace after those insertions. Only the selected insertion is returned.
Closing a resource early remains an explicit user choice.

For older compilers, move pending acquisitions inside the loop or acquire
after it, and use a concrete free factory with an explicit shared argument.
No change to generated cleanup order is required.
