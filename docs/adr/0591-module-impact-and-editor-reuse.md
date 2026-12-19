# ADR 0591 – Module dependencies and incremental checks

Fairy C v1.16 extends [ADR 0587](0587-incremental-build-and-editor-reuse.md)
without changing language 21, the SDK, workspace locks or CLI schemas.

## Shared module graph

The compiler and language server bind each import to a specific package
instance and module. The graph retains source identities, forward imports
and callers. It retains no checked trees. A snapshot must match file order,
module paths and import bindings before reuse. Missing or ambiguous
bindings disable the optimization. Dependency fingerprints propagate in
import order, with cycles or cancellation preventing a partial result.

## Persistent builds

On ordinary package misses the compiler still lowers inline providers and
lifted closure targets from current HIR. Their consumers can now supply
cached MIR. The module key includes the transitive provider fingerprints,
the consumer's own source and HIR, and existing compatibility inputs.
Inline providers contribute their checked inline identities. A closure
provider contributes its checked module, including capture initializers.
Changing an unrelated inline body in the same provider can invalidate
consumers. Dependency package interface and inline hashes remain binding.

Module records are read with at most four workers and assembled in stable
order. Verified records are kept without writing another generation.
For a mixed workspace with a single function-owning package, when more
than half of all modules are reused, the CLI may defer writing the complete
snapshot until the second request for the same package key. A disposable
hint in the bounded cache affects publication only. A missing hint cannot
authorize reuse. Bundle and restore paths keep their existing rules.

For ordinary local multi-file generic packages, the specialization key
uses the defining module and its transitive source inputs, including
manifest digests and package coordinates. It retains the specialization
ID, interfaces and ABI. The existing package scope applies when this
projection is unavailable. SDK storage and state policies stay unchanged.
All retained bodies still pass rebinding and program verification.

## Editor checks

After a clean body-only edit the editor follows callers, then their
dependencies. If this set is independent of all templates and there are
no SDK storage owners, previously checked generic facts stay in the editor.
An edit that can change a specialization plan keeps the shared set of
templates and callers. Since 2.94, non-generic declaration edits can use
the same graph. For modules with ordinary functions and private structs,
a source fingerprint includes public function spans, attributes and bodies.
With an unchanged fingerprint, a private declaration edit can omit callers.
Otherwise the editor follows reverse imports, including for ownership and
effect changes. Changes to imports, the public function name list or generic
declarations and unsuccessful subset checks fall back to full analysis.
Use `go test ./internal/languageserver -run '^$' -bench ThousandFiles -benchtime=30x`
to measure p95 analysis time for alternating body and private declaration
edits in a workspace with 999 independent peers. Run the disconnected edit benchmark with
`go test ./internal/languageserver -run '^$' -bench BenchmarkEditorDisconnectedGenerics`.
