# Language server preview 0.1.0

Build `go build -o .cache/fairyc-lsp.exe ./cmd/fairyc-lsp` on Windows (omit
`.exe` on other hosts). The separate `fairyc-lsp` executable speaks LSP 3.17
JSON-RPC over stdio. Protocol output is isolated from stderr.
No project builds, execution, downloads, lockfile writes or source writes occur.

Clean EOF is accepted only between frames. EOF after any header byte or before
the declared body is complete is `io.ErrUnexpectedEOF` and terminates the session
with exit code 1. Headers are bounded to 8 KiB, bodies to 9 MiB; duplicate
`Content-Length` fields reject even when the first value is negative. Frame
reads share the session context and check cancellation around body reads of at
most 32 KiB. A blocked reader still needs to be closed by its owner to unblock.
After consuming a complete frame, malformed UTF-8 or JSON receives JSON-RPC
`-32700` and an invalid request envelope receives `-32600`. Both use a null
response ID and leave the session ready for the next frame. Invalid framing
terminates the session.

## Capabilities

- Incremental document synchronization with monotonically increasing versions.
  Ranged UTF-16 edits in a notification use the text produced by earlier edits
  in that notification. A full-text replacement also works. The server rejects
  a whole batch if any range is invalid, any intermediate text exceeds the
  document budget or the sum of input document and replacement bytes across
  ranged edits exceeds 128 MiB. Rejection retains the previous buffer and
  records the rejected version. Semantic requests cannot use the stale buffer
  or its project analysis. Recovery requires full text at a higher version,
  or a close and reopen.
- Compiler syntax, type, ownership and unsupported-feature diagnostics.
  Source diagnostic codes, byte spans and human-readable wording come from
  the same compiler reports used by the CLI. The server maps these spans to
  UTF-16 positions in the current document version.
  For `E2105` owner moves, the main location marks the move. Clients that
  advertise `textDocument.publishDiagnostics.relatedInformation` also receive
  navigable owner declarations, borrow origins and known last uses from the
  current analysis, in UTF-16 coordinates. For `E1101` the primary range
  marks the invalid use. The same capability enables links to the resource
  declaration and the earlier ownership transfer when available.
- Definition locations from current compiler resolution facts.
- Read-only embedded SDK navigation for clients that set
  `initializationOptions.fairycSdkSourceNavigation`. The server returns
  `fairyc-sdk://stdlib/<sha256>/std/<source>.fy` locations and serves their
  exact text through `fairyc/sdkSource` with a `uri` parameter. The VS Code
  extension registers the content provider. The source hash ties coordinates
  to the matching embedded text across workspace reloads.
- Hover for resolved names and function declarations in a clean current analysis.
  It shows a plain-text function signature or symbol kind and name, with the
  checked value type when available. Unavailable or ambiguous facts yield no hover.
  Ownership hover also shows up to 16 source events for the same binding.
  Cleanup edges describe possible exits. See [ADR 0589](../adr/0589-ownership-traces-and-checked-edits.md).
- Find references to a resolved name across the current project analysis, including
  unopened local files and unsaved source overlays. Clients can include the local
  declaration, including unused nominal types, variants, fields, import aliases
  and parameters. Results are deduplicated, ordered by URI and position, and limited
  to 4,096 locations and the protocol response budget. Oversized results fail
  explicitly. The search covers recorded path uses and returns no references for
  unavailable or ambiguous analysis.
- Prefix completion for keywords, built-in types, module declarations,
  parameters, locals and exact imported-module public declarations. After
  `.` the checked receiver type selects visible nominal fields and methods.
  For an incomplete member expression the server can check a temporary
  in-memory overlay. Further syntax errors can prevent suggestions.
- Full-document semantic tokens for authored declarations and compiler-resolved
  names in the current clean analysis. Tokens use UTF-16 coordinates and
  distinguish declarations and read-only constants. An unavailable analysis
  returns an empty token stream. Results are limited to 32,768 tokens.
- Quick fixes for isolated missing or skipped punctuation reported by the
  parser. The server checks the resulting syntax at the current document
  version. A deletion must also preserve all other significant tokens and
  comments. For a missing semicolon, an empty client diagnostic list can use the
  server's single current diagnostic within the requested range. Clients need
  code action literals and versioned workspace edits.
- Optional quick fixes for a shared reference, a missing call effect or a
  dependent child close. For up to four independent diagnostics in one
  document the server rechecks unsaved sources, preserves the unrelated
  diagnostics and verifies a clean combined repair in memory. Only the
  selected versioned edit is returned. See [ADR 0593](../adr/0593-loop-ownership-and-dependent-factories.md).
- Rename for local bindings, function and method parameters, plain functions,
  owner-qualified callables, plain struct/resource fields and plain enum
  variants and payload fields across the current checked workspace.
  Parameter edits include verified named argument labels. Callable edits
  include qualified paths and type-checked receiver calls in loaded packages.
  Field edits include reads, writes and explicit initializer labels selected by
  the checked aggregate type. Enum edits include contextual constructors and
  switch patterns. The server recompiles all proposed edits together and compares
  resolved declarations before returning one edit per changed document.
  Open documents carry their
  current version. Closed documents carry a null version and their disk inputs
  are revalidated before the reply. The server leaves application of edits to
  the client. Consumers outside the loaded source graph, including separate
  test source roots, are outside this search. Standalone documents support
  local bindings, function and method parameters, private callables and plain
  struct/resource and enum members. The entry point name, method receiver this,
  attributed function names and aggregate layouts, and generic specializations
  are excluded. Start a shorthand-related rename at the declaration or another
  unambiguous use. The server expands a shared initializer token to an explicit
  field/value pair and verifies both bindings before returning the edit.
- Whole-document and range formatting for the current open text. The compiler's
  whitespace formatter normalizes CRLF, trailing horizontal whitespace and the
  final newline. It verifies the parser shape and significant tokens before
  returning an edit in the original document's UTF-16 coordinates. Unchanged
  or malformed text produces no edits. Range formatting limits whitespace
  changes to a nonempty selection and adds a missing final newline only when
  the selection reaches the end of the file.
- Unsaved new .fy sources under explicit project source roots.
- UTF-16 positions, including non-ASCII source and supplementary-plane characters.

Initialize with local workspace folders and add or remove them during the
session. The most specific containing folder bounds each document's project
lookup. Removing a folder keeps its open text and rechecks it as a single file
when no other folder contains it. The nearest `fairy.toml` inside the selected
folder identifies its package. If that exact package
directory is a declared member of a valid ancestor `[workspace]`, the nearest
such ancestor selects the project, so sibling members and the root's reachable
dependency closure remain available. A nested package that its ancestors do not
declare stays in its own project scope. Selection never goes above the
selected folder or through a symlinked package directory. Declared members,
local dependencies and the bundled SDK are loaded using the compiler's ordinary
workspace rules. Source contents are overlaid in memory and receive fresh graph,
digest and compilation identities. A file without a manifest receives
single-file compiler analysis.

When edits stay inside function bodies, the server can reuse checked trees
and editor facts from the last clean analysis. It rechecks edited modules,
their transitive importers and the dependencies needed for that check.
All modules declaring generic functions and their importers participate in
the same check so that adding or removing a specialization updates every
caller. A successful partial check retains the module graph in memory for
subsequent edits with matching source identities and import bindings.

Changes to declarations, imports, the lock or SDK trigger a whole-project
check. The server also checks the whole project when the selected modules
cover every file, a partial check fails, or the project uses generic
aggregates or SDK storage authority.

An unsaved edit refreshes the edited project and other open projects whose
resolved source directories can include that file. For an independent project
with an established snapshot, diagnostics stay at their last published
version until a recheck is needed. Before answering a query in a deferred
project, the server validates its current project and files. Watched changes
to source files, manifests and locks recheck open projects, including their SDK
selections. A canceled recheck leaves the pending work available for recovery.

When a project has a valid `fairy.lock`, the editor uses its bundled SDK pin.
Unsaved source edits are analyzed with that SDK even if the edited source
differs from the lock. A workspace with no SDK pin uses the default bundle.
Changes to the lock invalidate the analysis, and an invalid lock or unavailable
SDK is reported as a workspace analysis failure. SDK definition links return
the exact embedded source bytes for the selected revision.

When a workspace cannot load, publish the precise syntax diagnostics that are
available and an explicit unavailable diagnostic for affected open files; never
reuse stale definition results. Completion can use the last clean declaration
snapshot while the user is typing invalid syntax. That fallback is a suggestion,
not a current compiler fact.

## Editor setup

For VS Code install the development extension from `editors/vscode`, with its
production npm dependencies, and set `fairyc.server.path` to the absolute
language-server executable path. Language-server activation requires workspace
trust. Syntax support works without the server.

The VS Code development extension 0.1.2 assigns attribute scopes to
`@effects`, `@must_use` and other attribute names. Nominal types such as
`bytes::Buffer` are scoped as namespace/type in declarations, return types,
parameters, fields and single-line generic/array types. Ordinary calls such as
`bytes::empty()` remain functions. Comments and strings retain their own scopes.
These TextMate rules use syntax positions. The language server provides
semantic tokens when the current compiler analysis is available.
Theme settings choose the actual colors. Reload the editor after updating the
development extension files to load the regenerated grammar.

For Zed use `editors/zed`, with the local grammar-repository instructions in its
README. Set `lsp.fairyc-lsp.binary.path` to the executable path. Its small Rust
adapter launches the same server; it does not download tools.

## Explicit preview limits

Up to 64 workspace folders per session, 32 open documents, 8 MiB per source document,
32 MiB total open text, 9 MiB per framed message, and the compiler's existing
workspace/source guards. A session retains at most 128 MiB of analyzed source in
unique `View` and last-clean analyses. The charge covers each loaded workspace
catalog, including declared members outside the root-reachable closure, and
closed source files retained by diagnostic positions after failed loads, and
counts shared analysis pointers once. This is a source-byte retention proxy,
not an AST/HIR heap measurement. When it is exceeded, the least recently used
analysis is evicted; affected open files receive an unavailable diagnostic and
reload their project on the next definition or completion request. One incoming
workspace is still loaded and parsed under the existing 64 MiB workspace guard
before retention admission; the 128 MiB figure limits retained source, not
transient project-load working memory. Workspace reloads reuse private syntax
trees for byte-identical local files. For a changed local file, the lexer can
resume after a checkpoint with an identical byte prefix and lookahead. It can
reuse an identical suffix when the new scan reaches the matching token boundary,
shifting reused spans to their new positions. If the previous clean parse has a
top-level checkpoint whose consumed and observed tokens still match exactly,
the parser also resumes after that prefix. When parsing reaches a matching
top-level boundary in the verified token suffix, it reuses the remaining
declarations with current source spans, documentation and node IDs.
Reused tokens, literal expansion, nodes and parser work count toward the
same budget as a fresh parse. With no eligible checkpoint, the corresponding
stage starts from the beginning. Each
generation can retain an estimated 8 MiB of syntax and checkpoints, with a
separate 16 MiB session limit. Each affected project still goes through the
ordinary semantic and MIR analysis path.
Work is synchronous with cooperative cancellation of superseded requests and
edits. Saved external changes are refreshed on watched-file notifications.

The grammar is for editor recovery, not a substitute for semantic checking.

This is a local preview, not a Marketplace/Zed-registry release. Windows native
server and Tree-sitter tests do not imply a Zed/WASM or macOS/Linux GUI smoke test.

## Contract cleanup navigation

Generate a [v3 editor report](../cli/command-contract.md#editor-navigation-evidence-in-299)
after saving the workspace. In a trusted VS Code workspace, put the cursor
on a mapped factory, acquisition or release call and run **Fairy C: Show
Contract Cleanup Sites**. Select the JSON file. The references panel shows
the matching resource's drop exits in that caller and its direct release
calls in the root package. A move can leave an exit with no drop.

Servers advertise `experimental.fairycContractCleanup`. Send
`fairyc/contractCleanup` with a versioned `textDocument`, UTF-16 `position`
and the parsed `report` object. The result is a deduplicated `Location[]`.
An unmapped cursor yields an empty array. Stale versions, changed workspace
sources, unsaved source changes and mismatched input fingerprints return
`-32801`. Save and regenerate the report. The command accepts reports up to
8 MiB. The server does not retain reports or invoke Clang on edits.

The checks cover the two named headers and contract file. Regenerate after
changes to transitive includes, the sysroot or compiler configuration.

## Reviewing ownership after a dependency change

Before replacing a local provider, run
`fairyc ownership-diff --callers . > baseline.json` in the verified
language 23 caller workspace. Pass the **file contents as a UTF-8 string**
in `initializationOptions.fairycCallerBaseline` when starting the server.
Preserve the CLI field order. The complete initialize message must fit
the 9 MiB framing limit. Restart with a new snapshot to switch baselines.
Without this option the usual incremental checks apply.

In a matching caller workspace, hover over the call name. The server uses
current verified MIR spans and owner slots from the open document overlays
and compares provider contracts with the CLI substitution rules. This
requires a full check when the analysis changes. A moved call is reviewed
at its new position. Unknown or indirect calls require manual review.
A conflict includes the first affected path and its before and after
values, such as the release function, live parent slots or nonzero-status
cleanup obligation. An invalid current program or a different root has no
review. A missing review conveys no approval.

Clients may include the current integer `textDocument.version` on hover.
A mismatched version returns ContentModified (-32801). Clients should
discard replies if the document changed in transit. Hover is read-only.
It neither inserts cleanup code nor authorizes compiler optimizations.

### Host ABI review

When `experimental.fairycHostABI` is true, request `fairyc/hostABI`
with a `textDocument` containing `uri` and `version`. Optionally include
a parsed `baseline` and the expected current `planSha256`. The result
uses the [CLI review contract](../cli/stable-cli-contract-v0.md#review-and-check-a-c-host-abi).
Open Fairy buffers participate in the review. The manifest and C files
come from disk. The request neither invokes a C compiler nor creates edits.
Removing a host call can report both an import removal and reduced
execution requirements. A removed symbol uses its baseline location.
Stale document versions, mismatched plans and unavailable reviews
return `-32801`. Refresh the inputs before requesting another review.
