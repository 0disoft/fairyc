# ADR 0581 – Module and nominal MIR reuse

Fairy C 1.5 extends the Go CLI's opt-in persistent MIR cache. Language 21,
SDK 2.0.0, native lock v2, public interface v6 and the build receipt remain
unchanged. This supersedes the nominal-type exclusions in ADR 0579.

## Invalidation

The compiler analyzes the entire current source first. For ordinary local
packages with multiple function-bearing modules, a package miss can now
reuse individual module bodies. The key binds the compiler, SDK, ABI,
features, package coordinate, source file, resolved direct imports, checked
module, public interface and dependency hashes. An edit that changes the
package's public interface conservatively invalidates all its module keys.
Renumbered HIR can also cause a miss. The editor and CLI use the same import
graph builder. Only the CLI persists these MIR projections.

Module records use the bounded local package store. They contain stable bodies,
their package's projected type context and source-local binding positions.
Their total publication budget per package is twice the package artifact
limit. They are optional and excluded from exported package bundles.
An unavailable record or incompatible declaration leads back to source.
Only ordinary sessions with partial reuse enabled take this path.
Specialized generic, inline, closure and state workflows keep existing paths.

## Reassembly

Lower current declarations first. Rebuild function identities including
resource cleanup receivers. Merge cached context projections into the current
context and require an exact match. Resolve foreign symbols against current
ABI, types and ownership. Rebind calls and local positions before consuming
a function at its source signature. Charge retained array constructions
against the same expansion limit as fresh code. The combined program takes
the ordinary compiler verification path, including cancellation.

The private compilation encoding advances to /4. Old records miss and will
be rebuilt. Exact-compiler bundles must be re-exported and signed again.
No edits to manifests or existing source locks are required.

## Observation

Small single-package development builds keep the existing direct-check
shortcut when no persistent cache exists. To opt into module reuse there,
run `fairyc lock --native`, then `fairyc check --locked --cache`, then
`fairyc build --locked --cache --explain-cache`. After editing a function body, refresh the native lock and repeat only the build. The optional `packages.modules_reused` field counts
reused modules inside package misses. Whole package hits are counted
separately. A final image hit avoids the MIR lookup entirely.
A partial MIR hit does not guarantee a wall-time improvement or eliminate
semantic analysis, C emission, lock generation or linking.

Regression tests include TestPartialNominalAndModule, TestRetainedArrayBudget
and TestLockedModuleReuse in internal/workspacecompiler, internal/mir
and internal/cli.
