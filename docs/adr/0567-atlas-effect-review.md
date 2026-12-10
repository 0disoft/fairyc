# ADR 0567 – Atlas effect review

- Accepted on 2026-12-11

Use a standalone experimental command to review how a locked dependency
graph contributes declared effects. `internal/atlasmap/effect_review.go`
combines declaration metadata with the logical-v3 exact-current call join.
The Go CLI selects `fairyc.atlas-effect-review/v1` through `atlas-effects`.
The stable check report and map formats retain their current schemas.

Reports distinguish what the query subject declares from what reached callees
declare. Foreign calls remain visible even when their declarations carry no
effects. The report also preserves workspace-level call omissions and marks
unjoined cleanup edges so incomplete evidence cannot imply absence of effects.

The [command contract](../atlas/effect-review-v1.md) defines report fields,
scope, and limits. Local CLI tests use a locked dependency change, foreign
call sites, concrete generic implementations, and indirect closure calls.
