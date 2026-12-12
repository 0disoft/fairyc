# ADR 0589 – Ownership traces and checked editor edits

Fairy C 1.14 extends ADR 0583. The Go CLI and language server use the
same optional source events. A declaration span includes the package,
file and byte range, keeping identically named bindings separate after
incremental checks. The editor replaces events for affected files using
the current analysis.

`fairyc explain ownership src/main.fy:76` selects a one-based line in
the root package. For each tracked binding on the line it prints state
before the first selected use, the parent when known, and source sites
for acquisition, explicit borrowing, movement, consumption, explicit
close and possible cleanup. Foreign calls can also show their contract.
For a raw pointer, acquisition denotes the binding of the slot. The
trace is in source order. Different exits may be mutually exclusive.
A cleanup edge at a propagation site applies to the error path.
No trace certifies external C behavior.

When a client supports versioned edits, the editor can offer a shared
reference for E1006, a missing effect declaration for E7102 or an
explicit local child close for E1110. It tests at most four local
`@closes` candidates before a standalone call. These actions require
a single current diagnostic and a clean verified in-memory workspace
after the proposed insertion. The user chooses whether to change
effects or cleanup timing. No edit is applied by the server.
E1101 retains the links to the original declaration and transfer.

The [SQLite index](../../examples/sqlite_index) exercises both the
ownership trace and header report with an actual dependent statement.
Source language, SDK, lock formats and stable JSON schemas stay unchanged.
