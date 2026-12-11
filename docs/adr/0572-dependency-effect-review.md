# ADR 0572 – Dependency effect review

Extend [Atlas effect review](0567-atlas-effect-review.md) to compare the
locked consumer with the staged package update. Reuse the test planner's
verified cleanup bindings and the snapshot's per-caller site deduplication.
Keep compiler-local identifiers out of serialized maps.

The recipient chooses whether to inspect the comparison or require a
bounded result without new effects. Compute it locally before publication
and keep signed review evidence and build receipt bytes independent of
this option. Existing review commands retain their default behavior.
See the [policy contract](../atlas/effect-review-v1.md#dependency-update-policy).
