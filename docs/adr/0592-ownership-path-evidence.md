# ADR 0592 – Representative FFI ownership paths

Fairy C v1.17 extends [ADR 0588](0588-ffi-ownership-paths.md) and
[ADR 0589](0589-ownership-traces-and-checked-edits.md). The source
obligations and compiler acceptance rules are unchanged.

## Evidence

Review requests and editors with diagnostic related information enabled
collect witnesses during the existing semantic walk. Each live pending
or finished state has one representative prefix. Branches share immutable
prefixes, and joins retain separate witnesses for each continuing state.
A return or propagating error can therefore show the pending route even
when a sibling branch transferred ownership. An acquisition ends at
adoption or consumption. Subsequent moves belong to the binding history.

The obligation anchor identifies the acquiring call or cleanup body.
A witness has up to 16 steps. Longer routes keep the first 15 steps
and the final event and set `truncated`. A repeated output binding can
be identified at the anchor alone. A switch case identifies its arm,
an implicit exit points at the closing brace and `propagate` marks the
error edge of a question-mark expression. The language server attaches
available steps to the corresponding unsupported diagnostic and replaces
file-local evidence on incremental edits. No evidence is serialized into
build artifacts or the Atlas pack.

## Reading the review

From `examples/sqlite_resource` run

```sh
fairyc explain ownership src/sqlite.fy:46 --paths
fairyc explain ownership src/sqlite.fy:46 --json
fairyc experimental atlas-ownership sqlite --json
fairyc ffi-check sqlite --header native/sqlite_adapter.h --ownership-report --json
```

The selected acquisition reaches adoption on line 48. The whole module
also contains a conditional cleanup for `Database.handle`. A matched C
signature does not establish that the C implementation honors its contract.

Locations are source-root-relative files with zero-based UTF-8 byte
offsets and exclusive ends. A line review selects anchors and retained
steps by starting line plus source events for each selected declaration.
The `uses` list is in source order and may contain mutually exclusive
events. Foreign call events use empty state and name. Module reports
list link names with comma-separated parameter and result ownership
slots (empty slots are retained), scalar or unchecked declarations, and
child-before-parent dependencies as `DependsOn(...)` origins.

`sourceVerified` describes the workspace. `status` describes only the
selected evidence. Incomplete paths or source errors give `partial`,
otherwise unchecked declarations or calls and empty module reviews give
`unchecked`, otherwise the review is `verified`. Only a completed header
probe gives `header: matched`. A partial workspace can supply paths but
cannot supply verified module contracts. No route proves C behavior,
aliasing outside the modeled subset or runtime execution frequency.

Rollback to the prior CLI requires dropping these opt-in flags and the
experimental command. No workspace, lock, SDK or language migration is
required.
