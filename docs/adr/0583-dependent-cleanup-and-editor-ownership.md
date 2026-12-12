# ADR 0583 – Dependent cleanup and editor ownership

Fairy C 1.7 extends the caller rules in [ADR 0578](0578-dependent-resources-and-ownership-review.md).
The Go compiler retains language 21, SDK 2.0.0, public interface v6,
lock v2 and the existing runtime and C ABI. Older compilers reject
`@closes`. For portability, use direct references and lexical cleanup.

## Closing a child before its parent

In the [SQLite example](../../examples/sqlite_resource/src/main.fy),
a function can release a statement before moving the database.

```c
@closes(child)
@effects(filesystem)
fn void finish(sqlite::Statement child) {}

@effects(filesystem)
fn Result<i32, i32> prepare_once(i32 scenario) {
    let db = sqlite::open(scenario)?;
    let alias = ref db;
    let statement = sqlite::prepare(alias, scenario)?;
    finish(statement);
    sqlite::close(db);
    return .ok(0);
}
```

A shared reference may now pass through a chain of immutable local
bindings rooted in a live owner or an immutable shared parameter.
Each factory still names one parent. Mutable aliases, arbitrary reference
expressions and escape through general by-value calls remain unsupported.

A private, safe, non-generic free function marked `@closes(parameter)`
must have an empty body, one immutable resource parameter by value and
a void result. Declare the required cleanup effects as usual. Only a
standalone direct call with the named child can end its dependency.
The ordinary parameter cleanup runs once when the function returns.
No additional drop operation is emitted. Reusing that child produces E1101.

Every live sibling protects the same owner. Reachable branches must
agree on whether the child is live (E1104). A path that returns early
uses reverse lexical cleanup and does not participate in the join.
If preparation fails above, propagation cleans up the database.

## Diagnostics and hover

Moving, overwriting or exclusively borrowing a protected parent now
reports E1110 in place of an unsupported-source report. The CLI and
`check --json` include the owner and one blocking dependent as related
locations with roles `owner` and `dependent`. Clients that request LSP
related information receive both links. End the child scope or close
all children before moving the parent. The editor leaves that choice
to the programmer because an earlier cleanup can change observable effects.

Editor analysis requests source spans for resource bindings, tracked uses
and annotated foreign calls. Hover reports state before the operation,
the child's parent, attempted transfer or close, and foreign parameter
and result modes where available. A raw pointer's state describes the
tracked slot only. On errors only available unambiguous ownership facts
are shown. No whole-environment snapshots are required.
