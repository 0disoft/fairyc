# Atlas effect review v1

Use the Go CLI to review the effect declarations visible from a package or
one Fairy C function. Run `fairyc check` to refresh a workspace's lock after
an intended edit. Effect review reads the locked workspace in each revision,
so a stale lock fails before any JSON is written.

```sh
fairyc experimental atlas-effects --package-uid example.app
fairyc experimental atlas-effects --package-uid example.app --symbol "$entry_symbol"
```

Use the visible or full SymbolId from [`atlas-symbols`](../cli/command-contract.md).
Append `#<specialization-id>` to review a single concrete generic implementation.
Without the suffix, Atlas visits the recorded implementations of a generic
declaration. A UID that matches several feature instances is an invocation error.

## Report

The command writes one deterministic JSON object with `schema` set to
`fairyc.atlas-effect-review/v1` and `scope` to `resolved-call-effects`.
`packageUid` and `packageInstance` identify the exact subject package. A function
query also returns `entry` with its package instance, module, name, visible
SymbolId, and specialization when selected.

| Field | Meaning |
| --- | --- |
| `declaredEffects` | Sorted names declared by the entry function. In package scope, this is the union of function, foreign function, and resource cleanup declarations owned by the package. |
| `reachableEffects` | Sorted names declared by callees reached from the entry or from the package's callable bodies. Atlas follows exact direct calls across the locked dependency graph. A reached foreign declaration contributes its annotation when available. Its implementation is still opaque. |
| `effectSources` | Effectful declarations with their package instance, module, name, visible SymbolId, and effect names. `inSubject` and `reached` identify why a declaration contributes. Both can be true for a declaration reached through another call. |
| `calls` | Traversed edges with caller and callee symbols, package-relative source path and half-open byte range. `direct` comes from the Atlas join, `drop` links an owner to a resource, and `cleanup-call` identifies a recovered ordinary cleanup call. Repeated drops of one type in a function can share a representative site. |
| `externalCalls` | Reached foreign call sites with the caller, ABI, link name, package-relative source path, and half-open byte offsets. An unannotated foreign call still appears here. |
| `omissions` | Sorted reasons the report cannot cover all calls. An indirect closure or an unretained cleanup call is reported at workspace scope because the underlying snapshot has no per-caller record for it. `generic-template-bodies` indicates that only recorded implementations were traversed. `drop-targets-not-joined` indicates that Atlas observed drop operations without joining them to cleanup bodies. `call-limit` marks truncated combined edge evidence. `symbol-limit` indicates that traversal stopped admitting further endpoints. |

Compare `reachableEffects` and `effectSources` between the locked baseline and
the proposed revision to see which callees introduced effects. An empty effect
list only describes the declarations the report could inspect. `state` is
`partial` when the report has foreign calls or omissions, and `bounded` otherwise.
These states describe static call evidence. A declaration is a statement of
authority, and the report makes no claim about which calls execute at runtime.

The preview admits up to 256 packages, 65,536 resolved call records, 65,536
reached foreign call records, and 4,096 traversed declaration or specialization
endpoints. Package, call, and 4 MiB final JSON limit failures produce an
invocation error without a partial JSON value. Effect review writes neither
workspace sources nor the lock. It uses the existing logical-v3 Atlas facts
and leaves the `fairyc.check-report/v1` schema in `fairyc check --json` intact.

## Dependency update policy

`experimental registry-update-review [--batch] --effects` and
`review-bundle replay <trust.json> <review.zip> <sha256> --effects` add
a `fairyc.registry-effect-delta/v1` object under `effects`. This inspection
does not publish a workspace. Both sides must pass analysis. The recipient
computes the comparison from the locked baseline and staged candidate in
memory. Signed ZIP contents and the original replay check remain unchanged.

`before` and `after` are root-package reports. `added` and `removed` compare
sorted reachable effect names. An existing root annotation does not hide a
new effect in a dependency. A new path to an already reachable effect will
appear in the call evidence without adding a new effect name.

| Decision | Rule |
| --- | --- |
| `deny` | At least one newly reachable effect. Reasons include `added:<effect>`. |
| `unknown` | No known addition, but either side has incomplete coverage. Reasons identify the side and the opaque boundary or omission. |
| `pass` | Both reports are bounded and no reachable effect name was added. |

Use `--deny-new-effects` instead of `--effects` to require `pass`. On replay
place it last, after any workspace and build arguments. A policy rejection
exits 7 and leaves the destination unpublished. Re-run with `--effects` alone
for the full comparison. Both modes limit the comparison JSON to 4 MiB.
Without either flag the original review paths skip the extra analysis.

Cleanup evidence uses verified MIR from the current check. The logical-v3
map stays unchanged. Unresolved cleanup bindings, indirect calls and reached
external C calls cannot establish complete coverage. The policy compares
declared effects within this scope. It does not audit native code or prove
runtime behavior.
