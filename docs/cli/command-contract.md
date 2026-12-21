# Command Contract

## Language 22 assistance

The [2.10 compiler contracts](../language/0020-compiler-contracts.md) add
`capabilities --json --features`, `capabilities --target <id> [--json]`,
`check --backend <c|native|interpreter> [--target <id>] [--locked] --report`
and `fix --preview --all`. Existing v1 forms keep their schemas.

`fairyc capabilities --json` reports compiler support independently of installed
tools. `fairyc fix --preview` checks a single insertion in a workspace overlay
and never publishes edits. See [output contracts](output-and-exit-codes.md#language-22-assistance)
and [scoped jobs](../language/0019-parallel.md).

The Go CLI accepts an explicit browser target in v3.5. See the
[experimental wasm32 profile](../abi/wasm32-emscripten.md) for the
optional admission fields. In v3.6, `recordLayout: true` allows
`fairyc layout <struct> --target wasm32-unknown-emscripten [--json]`
for language 23 workspaces containing only natural `@layout(C)` records.
In v3.7, `check --target wasm32-unknown-emscripten` verifies language 23
source through MIR. This exact form accepts no additional flags and does
not select a backend. In v3.8, `experimental build-lib --target wasm32-unknown-emscripten --cc emcc`
accepts repeated `--export module::function=fairy_name`, a required
`--output build/name.zip`, and optional `--locked` and `--release`.
The [scalar library bundle](../abi/wasm32-emscripten.md#browser-scalar-libraries-in-38)
uses C11 with -O1 by default or -O2 in release mode. Executable builds remain blocked.
The optional [frame buffer profile](../abi/wasm32-emscripten.md#frame-buffers-in-39)
adds `--frame-buffer` for a single `fairy_step` export in v3.9. Its loader
returns a session and its build record uses `fairyc.browser-frames/v1`.
In v3.11, the mutually exclusive `--abi5-cells` option links the
[ABI 5 scalar codec](../abi/wasm32-emscripten.md#abi-5-cell-transport-in-311)
with the fixed-memory scalar loader. Both options require the experimental
wasm32 library target and `--cc emcc`.
In v3.12, [`--f32-bits`](../abi/wasm32-emscripten.md#f32-storage-in-312)
transports each f32 parameter and result as a 32-bit word on this target.
It requires `--cc emcc` and excludes both `--frame-buffer` and `--abi5-cells`.
In v3.15, [`--abi5-runtime`](../abi/wasm32-emscripten.md#static-abi-5-runtime-in-315)
links the reviewed ABI 5 scalar runtime with emcc on wasm32. Choose only
one of `--frame-buffer`, `--abi5-cells`, `--f32-bits` and `--abi5-runtime`.
In v3.27, [`--cache`](../abi/wasm32-emscripten.md#local-link-cache-in-327)
opts a wasm32 library build into verified local reuse. It cannot be
combined with `--plan`. The option preserves the ZIP format.

On Linux targets, the detailed v2 report includes a `hardware` object with
`vectorWidths` in bits, `cpuQueries` and `specializations`. These describe
[compiler support](../language/0023-hardware-model.md), independent of the
CPU running the CLI. The plain v1 JSON report is unchanged.

## Workspace diagnosis

`fairyc doctor --workspace [--json]` inspects the current source graph, SDK,
host compiler, source lock, native profile keys, check-cache directory,
offline source availability and local review receipt. It does not compile,
install packages, fetch from the network or update files. Use
`prepare --all --dry-run` to compare native inputs with a real toolchain probe.
See [workspace health](output-and-exit-codes.md#workspace-health).

Use `fairyc doctor --workspace --deep [--json]` for a trusted Linux AMD64 GCC
or Windows AMD64 MSVC application. This runs the native probes used by `prepare --all --dry-run`.
It can compile and link temporary artifacts and populate user caches. It
does not publish binaries, run the application or update the lock.

### Stable build policy

From 2.89, `doctor --target <id> --json` includes `stableBuildPolicy` for registered
native-support profiles. The compiler field uses the detected driver when available
and the preferred one otherwise. Use `compilerReady` to check actual availability.
RISC-V keeps its separate doctor schema.

`build --plan --json` includes `stableHostPolicy` on a supported default host.
This describes the preferred C driver without running tools. The requested
backend and target can differ from the host, especially during cross compilation.
`cacheSupported` still describes the selected backend's cache option.

Both policy objects report `target`, `compiler`, `sourceLock`, `nativeLock`,
`finalImageCache` and `reviewEvidence`. Linux AMD64 GCC supports all four.
From 2.90, Windows AMD64 MSVC supports source locks, native locks and reviewed
builds. From 2.91, Windows also supports final executable reuse for locked
development and release builds. These capabilities
describe the driver. A successful build requires the installed tools to provide
the dependency reports. Unsupported drivers include a reason and suggestion.

Windows native locks require Visual Studio 2022 17.11 or newer with the
[linker input report](https://learn.microsoft.com/en-us/cpp/build/reference/link-repro-full-path-rsp).
Run `fairyc prepare --all` before using `fairyc build --locked` or
`fairyc run --locked` with either optimization level. A source-only lock is
insufficient. Older installations can still check sources with
`fairyc check --locked` and build without native locking.

The MSVC digest binds the profile, compiler and linker binaries, C front end
and optimizer, SDK version, include and library search roots, generated sources,
compiler and linker arguments, reported headers and linked libraries. Resource
builds include the resource compiler and compiled resources. This evidence
covers link-time inputs, not DLLs selected later by the loader. A changed
toolchain or installation path requires review and new host profiles. A failed
probe does not replace the previous lock. Back up the original lock before
upgrading if older compilers need to read it. Restore that copy on downgrade.

## Backend checks

`fairyc check --backend <c|native|interpreter> [--target <id>] [--locked]`
checks an executable workspace using the selected target and a source lock
when requested. Default target for this preview is x86_64-linux-gnu.
See [backend contract](../language/0015-backend-contract.md). No native tool
runs and no output binary is published. Existing source checks keep their
original options and output.

Linux `build --backend native` now reads [companion C sources](../language/0016-native-ffi.md)
from `fairy.linux.json` on AMD64 and RV64. Its `--locked` checks Fairy sources only.
Use trusted C inputs. Backend checks do not compile or link them.

## LLVM build and inspection

Use `build --backend native --cache --timings` for a baseline Linux build
with [incremental reuse](../language/0017-incremental-native.md). The optional
timing report goes to stderr. Explicit `--jobs N` requires a cached native
build and a decimal integer from 1 to 16 without leading zeros. It caps
compilation workers and selects timing format v2 when requested. It does
not change cache identity. The C backend retains its own timing format.
Combine `inspect --asm`, `--registers`, `--cost`, `--bounds`, `--allocations` and
`--vectorization` with the existing function and file filters. See the
[inspection contract](../language/0024-native-inspection.md) for register,
spill and vectorization evidence. These switches do not change the program.
See [ownership and range proofs](../language/0025-ownership-optimization.md)
for the additional static counts in `--cost` and `--bounds`.

For `--target x86_64-none-elf` and `--target riscv64-none-elf`, the native
build writes `build/<target>/<name>.o` without linking. Use whole-module
compilation without `--cache` or `--jobs`. See [freestanding targets](../language/0014-native.md#freestanding-x86-64).

## Workspace preparation

`fairyc prepare [--release | --all] [--dry-run] [--json]` prepares an executable
workspace on Linux AMD64 GCC or Windows AMD64 MSVC. The default prepares development. The release
flag selects only release. The all flag selects development followed by release.
Each includes build and run evidence. Use `lock` for source-only projects and
`lock --native` for verified-input preparation. Debug locks require Linux AMD64 GCC.

The compiler checks the program once, compiles and links each variant in
temporary storage and rechecks inputs before one observed update of
`fairy.lock`. It never executes or publishes the application. A failed
variant leaves the previous lock intact. Source changes discard obsolete
profiles. With matching sources, unselected entries are retained.
Dry runs do the same compilation and comparison without writing the lock.
See the [report contract](output-and-exit-codes.md#workspace-preparation).

For language 20, use `migrate --plan` first. Resolve ownership issues at the
reported file, line and byte column. Back up manual edits separately.
Run `migrate --apply`, `prepare --all`, then `check --locked` and
`run --release --locked`. Use `migrate --rollback` to restore the original
manifests and lock before reopening with the previous compiler. See
[ADR 0577](../adr/0577-language-21-ownership-and-explicit-locks.md).

## Signed package bundles v2 (Go CLI, Linux AMD64 GNU)

- `package-bundle export --v2` produces an unsigned canonical bundle.
- `package-bundle verify <bundle> --trust <policy>` checks a detached signature at `<bundle>.sig` and verifies the combined program.
- `package-bundle import <bundle> --trust <policy> [--dry-run]` stages matching package records and lowers local misses. Dry-run suppresses cache publication.
- `package-bundle build <bundle> --trust <policy>` builds directly from the checked staging result and writes evidence to stdout.

All four forms accept a final `--release`. See [ADR 0585](../adr/0585-signed-package-bundles-v2.md)
for key rotation, package scopes, signing and recovery.

### Experimental mixed module transfer (3.26)

Append `--mixed-modules` on both sides, after `--dry-run` if used and
before `--release`. The option requires ordinary source with inline
functions and a resolved module graph. Use the existing source build for
closures, state transactions, generic workspaces or uncertain dependencies.

```sh
fairyc package-bundle export --v2 --mixed-modules > modules.json
# Sign the exact JSON line as modules.json.sig following ADR 0585.
fairyc package-bundle verify modules.json --trust trust.json --mixed-modules
fairyc package-bundle import modules.json --trust trust.json --dry-run --mixed-modules
fairyc package-bundle build modules.json --trust trust.json --mixed-modules
```

The producer excludes inline providers and their direct and transitive
importers. Only independent function modules from local, multi-module
packages are eligible. Staging allows at most 256 records including
locally rebuilt packages. Consumers recompute the graph, module keys and
owner coordinates, lower misses and verify the combined program before use.
Import publishes eligible module records only. The ordinary v2 format and
commands remain available without this option.

To compare warm compiler sessions, run the following from the repository root.

```sh
FAIRYC_MEASURE_MIXED_BUNDLE=1 go test -count=1 -v ./internal/workspacecompiler -run '^TestMixedInlineBundle$'
```

The fixture edits one file in a 100-module workspace. It alternates 30
checks per store after warm-up, comparing a local cache with one seeded
from producer projections. Times include session creation, checking and
close. They exclude workspace loading, initial transfer, signing, C
compilation and linking. The feature remains opt-in because a 20% p95
reduction has not been demonstrated.

## Generic ownership review (Go CLI, language 21)

`fairyc ownership-diff --templates <baseline-directory> <candidate-directory>`
opts into v2. Both workspaces must check successfully and share the same
root package identity. See [ADR 0584](../adr/0584-generic-reuse-and-contract-review.md)
for comparison rules and persistent generic cache eligibility.

## C header checks (Go CLI, language 21)

[ADR 0582](../adr/0582-ffi-contract-and-header-checks.md) defines
`ffi-check <module> --header <header>`, supported C types and the
distinction between signature checks and ownership review.
[ADR 0588](../adr/0588-ffi-ownership-paths.md) adds
`--ownership-report [--strict]` after the header path on Linux AMD64 GCC or Windows AMD64 MSVC.

## C resource contract suggestions in 2.93

Run `fairyc bind native/sqlite_adapter.h --suggest-contracts` from
[sqlite_resource](../../examples/sqlite_resource). The command reads a
header up to 4 MiB and writes a [JSON report](../../spec/cli/handle-suggestions-v1.schema.json)
to stdout. Each proposal includes the two signatures and matching evidence.
Check the target and SHA-256 of the input header before review. Included
files are outside this digest.

The host ABI determines supported scalar parameters, pointer returns,
integer descriptors and final double-pointer outputs. Matching uses prefix
or suffix pairs such as open/close and prepare/finalize. An immediately
preceding C comment can specify `@ffi_release(dispose)`, `@ffi_owned(Result)`,
`@ffi_out_owned(output)`, `@ffi_out_owned_success(output)`, `@ffi_consume(handle)`
or `@ffi_consume_success(handle)`. Success means zero status. Use
`@ffi_parent(demo_open) @ffi_borrow(database)` for a borrowed first argument
from an output handle. Ambiguous or unsupported declarations can be omitted.

Review failure behavior, nullability, release order and effects against the
C implementation. A name match alone cannot establish them. Copy only
approved contract objects into the resources array of a separate
`fairyc.handles/v3` plan, parents first. Replace each null effects field
with the reviewed array (empty only if appropriate). Run
`fairyc bind native/sqlite_adapter.h --contracts plan.json --output reviewed.fy`.
The generator emits fairyc-language/22 source. It rejects the report itself
and a plan with unresolved effects.

The checker tracks separate transfers into named fields and conditional
consumption of several fields under one status. Private single-call wrappers
can permute parameters if each is forwarded exactly once and the result is
returned unchanged, including via one immutable local. General wrappers
require separate review. The checker relies on the declared behavior of C.
See the [native library matrix](../../examples/libpng_resource/README.md).

## C bindings and header upgrades in 2.92

Run these commands in a trusted workspace with Clang on PATH. Native checks
use GCC on Linux AMD64 or the resolved MSVC C11 compiler and Windows SDK
on Windows AMD64. Header analysis and checks do not link or run the library.

```sh
fairyc bind api.h --review --target x86_64-linux-gnu --compare-target x86_64-windows-msvc
fairyc bind api.h --output api.fy
fairyc bind api.h --contracts handles.json --output handles.fy
fairyc bind api.h --review --compare-header previous.h --contracts handles.json
```

Generation selects the host ABI. Scalar functions and named natural-layout
scalar structs use the target data model. C long is 32 bits on Windows AMD64
and 64 bits on Linux AMD64. Both use 64-bit pointers and size_t. The layout
engine checks Clang's size, alignment and field offsets. Before writing,
the host C compiler checks the supported declarations and record assertions.
Output files must be new. Review any omitted declarations, including pointer
fields, bit fields, packed layouts, macro expansions and unsupported calling
conventions. Pointer ownership requires explicit contracts. Preprocessor
definitions alone are outside the declaration report.

Cross-target review uses Clang and may require a matching sysroot. It does
not establish that the destination toolchain or library is installed.
The review supports Linux GNU AMD64, AArch64, RV64 and Windows MSVC AMD64.

The last command emits [binding-diff/v1](../../spec/cli/binding-diff-v1.schema.json).
The positional header is the candidate. The baseline follows
`--compare-header`. Exit 0 indicates identical reviewed declarations and
exit 1 indicates changes. Missing declarations appear as null. The report
follows named type references in both headers. Optional `--contracts`
validates the handle plan against the baseline and lists affected factories,
release obligations and dependent handles. Affected names are review hints.
Check the candidate against the contracts separately before replacing existing
bindings. Use the workspace FFI diff to review actual Fairy C callers.

### Targeted header upgrades in 2.97

```sh
fairyc bind api.h --review --compare-header previous.h --target x86_64-windows-msvc --diff=v2
```

Use one `--target` for both headers and any baseline `--contracts` checks.
The target defaults to the host. A cross-target contract check compiles
the C assertions with Clang for the requested triple. A missing target
header or failed probe ends the review with a build failure. The tool
does not retry with host settings. Use `--compare-target` only for comparing
one header across two targets.

Omitting `--diff` retains v1. The optional
[binding-diff/v2](../../spec/cli/binding-diff-v2.schema.json) report adds
the effective `target`, `impactPaths` and `unresolved`. Exit codes stay the same.
V2 tracks typedefs separately from C tags and computes dependencies within
each header. It reports one shortest path per affected function on each
side where it is reachable. Each path lists declaration keys in `nodes`
and one `via` label per edge, such as `typedef`, `field:item`, `parameter:1`
(one-based), `return` or `signature`. A changed function has a one-node path.
References use Clang type spellings. Names outside the reviewed declarations,
including types from included files, can appear in `unresolved` even when
the headers match. Inspect these separately before relying on the impact
list. This comparison cannot prove binary compatibility or resource ownership.

### Resource contract upgrades in 2.98

From the root of [libpng_resource](../../examples/libpng_resource), put a
candidate adapter header at `next.h` and run

```sh
fairyc bind next.h --review --compare-header native/png_adapter.h --contracts handles.json --diff=v3 --module image
```

[Binding diff v3](../../spec/cli/binding-diff-v3.schema.json) requires an
approved handle plan. Review proposals separately before using them.
The baseline must pass its contract checks. Both headers use the same
optional `--target`. For every resource, `contractDecisions` explains whether
the candidate declarations are `compatible` (matching normalized signatures
and successful C assertions), `change_required` (removed or changed acquire
or release declaration) or `unknown` (unsupported declaration, unresolved
parent or failed candidate assertions). A failed joint probe leaves its
whole group unknown. Header analysis errors remain build failures.

Optional `--module` selects a root-package module in the current workspace.
The source check uses the current Fairy C workspace independently of the
C target. A verified mapping requires the declared resource type, factory
return type, foreign ownership annotations and direct acquire and drop calls.
The report lists direct calls by resolved symbol in the root package,
ownership paths and ordered cleanup exits of functions owning that type.
Exits include all drops in the function's cleanup sequence. Indirect calls
are outside the mapping. Missing links yield `unknown`. If the workspace
or module cannot be verified, `sourceVerified` is false and no locations
are asserted. Without the option there is no source assessment.

The comparison never applies edits. Exit 0 or 1 continues to indicate
unchanged or changed declarations. Read the decisions and source evidence
separately. Neither establishes that a C implementation honors its
ownership annotations. The [zlib example](../../examples/zlib_resource)
uses the same options with `native/zlib_adapter.h` and module `stream`.

### Editor navigation evidence in 2.99

Use `--editor` with `--diff=v3 --module <module>` from the workspace root.
For example, from `examples/libpng_resource` with the candidate in `next.h`:

```sh
fairyc bind next.h --review --compare-header native/png_adapter.h --contracts handles.json --diff=v3 --module image --editor > review.json
```

The exit status still describes declaration changes. A verified report
includes `source.navigation.workspaceSHA256` for the canonical source lock,
and three workspace-relative paths with SHA-256 digests in baseline,
candidate and handle-plan order. Each input must be a regular file of at
most 4 MiB within the workspace. Save a report under a separate filename.
Without `--editor`, the existing v3 output stays unchanged.
See [editor navigation](../editors/lsp-preview.md#contract-cleanup-navigation).

## Final executable reuse in 2.91

On Windows AMD64, prepare the matching native lock before building. Repeat
`fairyc build --locked --explain-cache=v2` with the same profile and inputs.
The user cache stores evidence only. A hit requires matching workspace and
toolchain identities, header and library contents, search directory stamps,
and the published PE digest, subsystem and AMD64 unwind checks. Discovery
can still run vswhere. A hit skips C compilation and linking. A missing or
replaced image requires a fresh build. Resource scripts, volatile project C
inputs, explicit deadlines and verified-local builds bypass image reuse.
The lock remains authoritative on a miss.

On Linux AMD64, ordinary development builds split generated function and
drop-helper bodies above 64 KiB into independently reusable groups. Smaller
inputs keep the single-unit path. Native lock generation still uses the
existing application partition policy and digest format.

## Build cache explanation (Go CLI, language 21)

`fairyc build --explain-cache` observes the normal build without enabling
additional caches. Add `--locked --cache` for persistent MIR reuse.
Use `--explain-cache=v2` instead to compare input groups with the previous
successful v2 observation for this workspace. Both forms work with `--json`
and exclude `--timings`. Both forms are invalid on
`run`. See [the output contract](output-and-exit-codes.md#build-cache-explanation).

[ADR 0581](../adr/0581-module-and-nominal-mir-reuse.md) extends 1.5 persistent reuse to local modules, nominal declarations and FFI.

[ADR 0580](../adr/0580-locked-native-object-reuse.md) documents 1.4 native lock generation and per-object reuse on Linux AMD64 GCC.

[ADR 0579](../adr/0579-package-reuse-and-signed-bundles.md) defines 1.2 package reuse, locked native image reuse and signed offline transfer.

[ADR 0578](../adr/0578-dependent-resources-and-ownership-review.md) defines the 1.1 dependent resource and ownership review contracts.

For language 21, [ADR 0577](../adr/0577-language-21-ownership-and-explicit-locks.md) takes precedence over the earlier ownership, SDK and lock rules below.


- Status: Draft
- Repository type: cli-tool
- Runtime implementation: Go Stage 0

This document owns planned `fairyc` command semantics. It does not claim that a command is implemented. Implemented commands must be marked with tests and a language revision before release.

`docs/cli/stable-cli-contract-v0.md` owns the cross-command configuration, exit-code, output,
machine-report, and hosted-runtime rules for the currently implemented stable surface. The sections
below retain each command's exact behavior and historical admission evidence.

## Experimental Atlas effect review

`fairyc experimental atlas-effects --package-uid <uid> [--symbol <symbol-id[#specialization]>]`
checks a locked workspace and writes one `fairyc.atlas-effect-review/v1` JSON report. The
[effect review contract](../atlas/effect-review-v1.md) defines package and entry scopes,
foreign boundaries, omitted call coverage, and report limits. This command selects its own
schema independently of `fairyc check --json`.

## Experimental Atlas impact, read-only MCP and structural body edit

ADR 0499 admits separately gated `atlas-impact`, `atlas-mcp --allow-impact`, and
`atlas-edit replace-body [--apply]` Go commands. The
[owning contract](../atlas/impact-mcp-edit-v1.md) defines current locked logical-v3 map identity,
uncertainty/limits, MCP lifecycle/permissions and root-private AST body preview/application.
No stable safe-change guarantee, arbitrary rename, new map schema or candidate parity is admitted.
Impact/MCP never update source or lock; apply leaves the lock stale for the next ordinary check.
Output failure can follow successful source replacement. The Go command
`atlas-edit preview-batch --package-uid <root-uid> --edit-file <workspace-file>`
validates multiple replacements together and reports the proposed file hashes
without writing source or lock files. The corresponding `atlas-edit apply-batch`
command uses the same arguments and publishes the verified file replacements.
The [Atlas contract](../atlas/impact-mcp-edit-v1.md) specifies rollback and
manual recovery after a partial apply.

The same [Atlas contract](../atlas/impact-mcp-edit-v1.md#semantic-diff) owns
`atlas-diff`. Use `--package-uid` for one package or `--workspace` with
`--max-packages` for the root-reachable graph. Both modes require the baseline,
declaration and output limits, and current locks in both workspaces.
Add `--affected` in workspace mode to report direct and transitive consumers of
changed packages in the two locked graphs.

The Windows Fairy impact producer now admits ordinary functions, C foreign
functions, structs, resources and enums in local packages, with checked composite
signature types and opaque external C calls. Only resolved calls consume the
call-join budget. Verified executable drop sites, the six canonical trap
categories, unsafe sites and move spans are retained in ordinary, specialized
and concrete cleanup summaries; relation inventories include all four, and
drops, may-trap, uses-unsafe and moves are exact. Checked calls require completed
CFG invocation, including deferred invocation rather than argument capture. Other uncollected relation families
remain explicitly unavailable. The source-selected v1/v2/v3 Windows validation
and remaining SDK/generic boundaries are recorded in
`docs/development/candidate-atlas-observed-relations-20261106.md`.
The six selected full authored-main Windows groups pass low/optimized at
`53728a07`; exact scope and remaining groups are recorded in
`docs/ops/windows-candidate-atlas-traps-cli-20261106.md`.
Unsafe production and its separately recorded current-source/command evidence
are tracked in `docs/ops/windows-candidate-atlas-unsafe-cli-20261106.md`.
Linux command selection remains separate. Body editing retains
its narrower selection policy; see the owning contract for exact admission.

## Experimental symbol-based test plan

`fairyc experimental test-plan --symbol <module::function|module::Resource::cleanup|symbol-id> [--package <package-uid>] [--symbol-package <package-uid>]`
recommends tests in one root-reachable local package. The default is the root package.
The selector accepts a qualified function name or a visible or full Atlas SymbolId.
Append concrete type arguments without spaces, as in `library::target<i32>`,
to select one checked implementation. A template selector without arguments
includes all of its checked implementations. Paths include the concrete type
arguments and do not mix calls from different implementations.
For a visible or full SymbolId, append `#<specialization-id>` from the current
Atlas catalog. The implementation must belong to that declaration in the
checked snapshot. Invalid or stale selectors return `all-tests` with
`symbol-not-found`.

Select a resource cleanup body with `library::Token::cleanup`,
`library::Token<i32>::cleanup`, or its resource SymbolId with a `::cleanup` suffix.
For one resource implementation, use `<symbol-id>#<specialization-id>::cleanup`.
A generic cleanup selector without type arguments includes every checked cleanup
implementation. A resource with no checked cleanup body causes `all-tests` with
`cleanup-call-coverage` when selected without type arguments.

The Go frontend discovers tests as for `test --list` and builds a fresh Atlas v3
index from the same checked source snapshot, including the selected package's
`tests/` files. The command runs no tests and reads or writes no lock or map files.

The `fairyc.test-plan/v1` JSON report contains `package_uid`, `symbol`, `recommendation`,
`tests` and `reasons`. In test-list order, each recommended test appears once with a
canonical `test` identity and one shortest `path` from that test to the selected function.
Use those identities with `fairyc test --package <package-uid> --exact <test>`.
The planner uses Atlas v3's experimental aggregate admission. Running a
recommended test still follows the stable test command's source admission.

`selected-tests` describes coverage of resolved call paths within the selected
package. The fresh verified MIR also connects resource drop obligations to ordinary
and specialized cleanup bodies. Paths can include `module::Resource::cleanup`
or `module::Resource<i32>::cleanup`. Cleanup paths can be conditional on control
flow or the active payload of a tagged value.
If cleanup graph construction exceeds 65,536 call observations and drop-type visits,
the command retains the ordinary Atlas paths and recommends `all-tests`.
For copied closures, the command follows immutable copies, direct struct fields,
and ordinary function parameters and results within the package. Returned values
are traced with the argument bindings of their call site. If each return can be
resolved, the planner includes all its possible targets. Paths through a branch
are conditional. When callers supply different closures to the same function,
paths retain the caller chain that supplied each target. Unresolved targets and
trace limits require `all-tests`.
Closure tracing allows 65,536 steps and up to 64 nested call, argument or
result lookups.
In the default package-local mode, missing symbols, unavailable Atlas data,
incomplete call facts, foreign or cross-package calls, templates without
checked implementations, and unmapped tests cause `all-tests`. A template
without an executable implementation in the current workspace does not limit
queries about other functions.
Traversal also recommends `all-tests` if it cuts off at 64 edges or 4,096 symbols.
Known paths are retained alongside the fallback reasons. Run `fairyc test --package
<package-uid>` for the full package suite. The recommendation covers call paths only
and has no effect on CI test selection.

Use `--symbol-package` to select a declaration in the root-reachable local
workspace, including in the test package itself. The test package still comes
from `--package`, and the report
adds `symbol_package_uid`. Steps outside the test package are prefixed with
their package UID. This mode joins current Atlas v3 partitions and follows
compiler-resolved direct calls and verified MIR cleanup paths, preserving
concrete implementation IDs. For example, a test that drops a value returned
by a dependency can be reached from that dependency's `Resource::cleanup`
selector or from a function called by the cleanup. Copied closure arguments
and results can also cross package boundaries. The planner tracks the caller
chain that supplies each resolved closure target within the same trace limits.
Unresolved indirect calls, foreign calls and incomplete cleanup analysis
require `all-tests` and retain any known paths. Cleanup recovery allows
65,536 call observations and drop-type visits across the workspace.
The join admits up to 4,096 packages and 65,536 call records.
An exceeded join budget reports `workspace-call-limit`. The same traversal
limits apply to the joined graph.

## Stable version inspection v1

`fairyc --version` reports compiler module version, SDK identity/version, language
revision, runtime ABI and embedded VCS revision/modified state. It is independent
of the current workspace and does not read manifests, refresh locks, or infer a
revision from the current directory. Unversioned local builds say `development`;
missing embedded VCS metadata says `unknown`. The report is bounded plain text
with a trailing newline. Extra arguments return exit 2 without a success report;
output failure returns exit 4. No JSON mode is admitted in v1.

The Go Stage 0 `fairyc` compiler and `fairyc-lsp` also accept
`--release-version`. They print the package's embedded `v`-prefixed SemVer tag
and a newline, or `development` for an unstamped build. This separate inspection
leaves `--version`, the LSP protocol version, and SDK identities unchanged. It
reads no workspace, accepts no extra arguments (exit 2), and reports an output
failure with exit 4.

## Stable SDK information v1

`fairyc sdk info --json` reports the Go compiler's default embedded standard
library in the [fairyc.sdk-info/v1 schema](../../spec/cli/stable-sdk-info-v1.schema.json).
It reads no workspace or lock, uses no native toolchain, and emits the same
UTF-8 JSON document with a trailing newline on every host for the same compiler
sources. Bad arguments return exit 2. An internal or output error returns exit 4.
Both `sdk --help` and `sdk info --help` show the Go CLI help.

The Go-only experimental command `sdk-contract <0.9.0|1.0.0-rc.1|1.0.0|2.0.0>`
inspects the SDK contract. SDK 2.0.0 reports eight combinations of the
optional allocator, JSON and vector modules. Dependent factories include
`dependsOn` with the parent parameter name. Historical versions retain
four combinations. See [ADR 0602](../adr/0602-allocator-owned-storage.md) for allocator selection.
The language 21 pin command accepts `sdk-pin 2.0.0`.

The report identifies the SDK, language, runtime ABI, and exact core and
core-plus-vector source digests. Each module lists its portable source path,
optional status, and sorted public declarations. Function signatures preserve
written types and parameters. Other entries identify the declaration's kind
and type name. `effects` lists explicitly declared effects. Modules and targets
are sorted by name and ID respectively.

For each module and target, `declaredForeignNames` counts distinct directly
declared foreign link names and `admittedForeignNames` counts the names accepted
by the compiler's C runtime or private vector contract. The counts describe
declarations, including private helpers, before reachability, type checking,
emission, or linkage. A module with zero declared names may still call another
module or use compiler intrinsics. The counts do not assert availability of
individual functions or full target support.

`nativeExecution` separately reports the recorded SDK execution scope.
`representative` denotes x64 tests exercising selected SDK paths in both build
profiles. See the [locked fixture tests](../../internal/cli/preview6_compatibility_test.go)
and [Linux runtime coverage](../development/linux-runtime-coverage.md).
`not-recorded` denotes no representative native SDK coverage in this report.
Linux ARM64 is opt-in and lacks physical SDK validation in this contract.

## Stable starter project creation v5

`fairyc new <package-name> --uid <package-uid>` creates one starter project as a direct child of the
current process source root. The name must be one portable lowercase kebab-case manifest name and
directory segment. The UID is mandatory manifest-v1 identity with at least two lowercase
dot-separated segments; it is never synthesized from the movable name.
The Go CLI accepts `--template console|v1|v2|win32` before or after the UID
pair. Omitting it, `console` and `v2` select the language 22 console starter.
Use `v1` for the language 21 console project. The Win32 starter and the
standalone candidate retain their previous behavior. Invalid arguments
return exit 2 before filesystem access.

The target must be absent. Console projects contain `.gitignore`, `README.md`,
`fairy.toml`, `src/main.fy` and `tests/main.fy`. The manifest sets version
`0.1.0` and source root `src`. Run `fairyc prepare --all` for native builds.

No `fairy.lock` is generated during creation. Files are exclusive creates under an opened root and synced before success.
An ordinary post-create failure attempts contained rollback. Creation records the new directory's
identity, verifies its opened root, and rechecks the target before recursive removal. A missing
target needs no further cleanup; a replaced target or unprovable identity is preserved and reported
as a rollback failure. The recheck and removal are separate operations, not an atomic guarantee
against hostile concurrent path changes. A process or host crash may leave a partial directory,
which a later invocation still refuses to merge or overwrite.

The internal Go `CreateWithOptions` entry optionally accepts a caller context and per-attempt
exclusive-write/root-close operations; nil fields retain Background and the host operations.
`Create` retains its required signature. Cancellation is checked between I/O operations and
after closing the project root, and failed/cancelled attempts still try identity-checked rollback.
Ctrl+C requests cancellation in the Go CLI. An in-progress filesystem call can
complete before rollback begins.

Success is exactly `created Fairy C package "<name>" at <name>`. Codes are 0 for success, 2 for
invocation or identity rejection, 4 for internal/output failure, and 7 for parent, target,
permission, filesystem, or rollback failure. Output failure occurs after creation and cannot undo
the project. No absolute parent path or raw operating-system error is part of stable output.

`--template win32` applies the same identity/containment/no-overwrite/rollback,
output and exit-code rules. Its embedded snapshot adds a hash-free native
input/button/result app, pure navigation test, IME guard, Windows build config,
prepared title/icon/version resources, `app.toml`, `fairy.desktop.json`, an optional
Go CLI verifier, ignore rules and license. Generation does not invoke external
tools, inspect MSVC/SDK, fetch files or create a GUI. A repository
checkout is unnecessary. Its initial product/EXE/ZIP names use the validated
package name, assembly identity uses the UID, and company is blank. Name is
bounded to 127 ASCII bytes and UID to 255 for resource compatibility. Edit
`app.toml` after creation for branding; `fairy.toml` owns version/language.
Creation is host-independent; native app builds require Windows x64 with
MSVC/Windows SDK. The compiler-generated starter uses built-in packaging. New
projects own their snapshot; creation never updates an existing app. Canonical
source files and the deterministic embed refresh command are documented in
ADR 0553; unit checks reject stale embedded inputs/defaults.
The current Win32 snapshot also includes reusable asynchronous reader/writer
transport, safe publication policy, shared native UI/layout helpers and headless
file-read/save examples.
These are starter application sources, not compiler/SDK runtime APIs or new
compiler options. Its app CLI documents `--scan FILE [--cancel-after BYTES]`
separately; creation still performs no native I/O job or GUI execution.

## Stable Win32 local packaging v1

ADR 0554 admits `fairyc package [--locked] [--json]` in the Go Stage 0 CLI.
The optional compile and link timeout flags apply to its release build.
It requires Windows amd64 and the current root's `app.toml` and Windows-subsystem
`fairy.windows.json`. Duplicate,
unknown or positional flags are rejected before filesystem access. There is no
output override, signing/upload/version bump, prompt, network or stdin.

A configured desktop `fairyc build` prepares resources from app/manifest settings
before native compilation. [ADR 0563](../adr/0563-built-in-win32-packaging.md)
defines the optional root `fairy.desktop.json` marker. The object
`{"schema":"fairyc.desktop-tools/v1"}` selects built-in tools for build and package.
Markerless projects also use the built-in resource and ZIP tools. Both workflows
require x64 MSVC/SDK. Console and unconfigured Win32 builds retain their existing
path. The compiler no longer executes project scripts for resource preparation
or packaging. Move custom build steps into an explicit external workflow.

The optional Go verifier uses the bounded runner in `tools/desktopcheck`.

Package always builds release and refreshes or verifies the lock according to
`--locked`. The built-in packager verifies the release PE and its resources
without starting the app. It builds a ZIP containing the EXE, rendered guide,
license and member SHA-256 list. It reads back each compressed member to check
its size, CRC and contents before writing the ZIP and a SHA-256 sidecar to
`dist/`. ZIP payload is bounded to 32 MiB and the archive to 33 MiB. The
bundled starter CLI verifier is an optional separate Go command.

The markerless path calls the existing helper with the built EXE and root/dist
and verifies the retained archive's SHA-256, size and containment from the helper
receipt before reporting success. Plain stdout is
`packaged: dist/<archive>.zip (unsigned, release, local only)` plus newline.

Receipt verification retains the project root and opens an ordinary, unlinked
`dist` directory beneath it. The directory identity must match before/after
open; the archive must be an unlinked regular file directly inside that
retained directory. An external directory link/junction or substituted directory
cannot certify an outside archive as `dist/<archive>.zip`. Declared and observed
archive bytes are each bounded by 33 MiB, inclusive. Read, close and cancellation
failures return no success report and do not modify either archive or receipt.
The internal Go `ParseReportWithOptions` entry optionally accepts caller context,
directory opener, per-chunk reader and resource closer, defaulting to Background,
Root.OpenRoot, Reader.Read and Closer.Close. The verifier counts bytes and hashes
the archive in one pass with a 32 KiB buffer. Context is checked around reads and
completion; blocked host I/O remains cooperative. `ParseReport` keeps its
existing signature and behavior.

--json emits `fairyc.package-report/v1`: schema, archive (relative), sha256,
exeBytes, zipBytes, signed=false, published=false. No absolute paths/helper chatter.
Statuses are 0 success, 2 invocation/unsupported project or host, 3 source,
4 internal/output, 6 tooling/resource/package validation, 7 workspace/manifest/
lock, invalid desktop marker or missing legacy packaging helper. Failure emits no success report. A completed
build may remain if later packaging fails; ZIP and checksum sidecar replacements
are not a crash-atomic pair. Output failure cannot undo published local files.

## Stable locked offline package restoration

`fairyc fetch --locked --offline` in the Go CLI restores the packages in
`fairy.sources.json` from the workspace archive cache. Both switches are
required. The command checks each archive's SHA-256 from the plan and the
extracted Fairy source digest and identity from `fairy.lock`. It verifies all
cached packages and existing destinations before installing any. An existing tree is reused only if its
contents match the archive. Each new package is published atomically. A
filesystem failure during publication can leave an earlier completed package
installed and the command can be retried.

Add `--dry-run` to print each proposed `install` or `reuse` action and the
totals without creating directories, acquiring a lock or writing files.
An existing fetch lock blocks the preview. The preview does not reserve
destinations or test write access. Actual restoration repeats validation.

Add `--json` with or without `--dry-run` for one success object on stdout.
Its `schema` is `fairyc.fetch/v1`. The boolean `dryRun` distinguishes proposed
actions from completed actions. Integer counts are `packages`, `cacheHits`,
`install` and `reuse`. The `actions` array follows source plan order. Each
entry contains `path`, `packageUid`, `version`, `sha256` (archive digest)
and `action` (`install` or `reuse`). Preparation failures produce only a
text diagnostic on stderr. No partial plan is emitted.

The command uses no network and writes neither the manifest, source plan nor
the lock. Run `fairyc check --locked` after restoration to verify the full
workspace graph. Default text output reports the same counts as experimental fetch with
zero downloads. Exit codes are 0 for success, 2 for invocation, 4 for output
failure and 7 for preparation failure.
[Offline workflow and registry proposals](../package/remote-sources-v1.md#locked-offline-restoration)

Go Stage 0 also exposes `fairyc source-bundle export <build/bundle.zip>` and
`fairyc source-bundle import <bundle.zip>`. The bundle carries the archives
bound to the exact source plan and lock bytes. After importing it into the
cache of a matching workspace, run `fetch --locked --offline` to install the
source trees. Both bundle commands operate offline. Invalid invocations use
exit code 2, package and file failures use 7, and an output failure uses 4.
[Source bundle format and workflow](../package/remote-sources-v1.md#portable-source-cache-bundles)

The Go experimental `registry-update-review` command checks a signed, exact
update to one direct dependency in a temporary workspace using cached source
archives. It reports the manifest and lock changes and the locked check
result for the loaded candidate.
Pass `--batch` before the input files to check two or more exact direct
dependency updates as one candidate. Batch mode uses its own JSON schema and
includes the affected lock entries. Before the four paths, add `--effects`
for an [Atlas comparison](../atlas/effect-review-v1.md#dependency-update-policy)
or `--deny-new-effects` for a check that rejects additions and incomplete evidence.
[Single review](../package/local-registry-preparation-v1.md#check-one-proposed-update-offline) ·
[Batch review](../package/local-registry-preparation-v1.md#check-multiple-proposed-updates-offline)

Use `registry-update-review-export` to publish a ZIP under `build/` with the
signed evidence and verified candidate archives. Use
`registry-update-review-replay` with the recipient's trust file and the
independently obtained ZIP digest to reproduce the batch review offline.
Append `--workspace <build/directory>` to publish the verified candidate as a
separate workspace for `fetch --locked --offline` and `build --locked`.
For a v2 review bundle, replay matches native configuration and declared C
and resource inputs against the recipient baseline and copies the verified
files into the candidate.
[Batch review transfer](../package/local-registry-preparation-v1.md#export-and-replay-a-batch-review-offline)

## Stable offline review bundles

The Go CLI supports `fairyc review-bundle export <trust.json> <catalog.json> <signature.json> <requests.json> <build/review.zip> [--single] [--verify-native]`
and `fairyc review-bundle replay <trust.json> <review.zip> <sha256> [--workspace <build/directory> [--build [--release]]] [--deny-new-effects]`.
For read-only inspection append `--effects` directly after the digest.
These two options are mutually exclusive. A strict policy rejection exits 7
with a diagnostic and empty stdout before native compilation or workspace
publication. A successful replay includes the optional `effects` object
when requested, except that `--build` preserves its existing build receipt.
See the [effect policy](../atlas/effect-review-v1.md#dependency-update-policy).
They use local inputs and the existing signed review verifier. `--single`
selects exactly one direct version update. Export without it requires at
least two changes. The experimental publisher command
`registry-prepare-release <local-repository> <full-commit> <build/kit.zip> --url <https-url> --sequence <n> --expires <UTC-RFC3339>`
produces the unsigned catalog, signing bytes and source ZIP described in the
[independent package workflow](../package/independent-release-v1.md). Export
prints a `fairyc.registry-review-export/v1` receipt for the ZIP. Replay
prints a `fairyc.registry-review-replay/v1` receipt with the input digest,
reproduced lock documents and locked check result. A publication receipt
includes the new relative workspace path. Exit codes are 0 for success, 2
for invocation, 3 for source diagnostics, 4 for output failure and 7 for
preparation, verification or publication failure.
Append `--verify-native` to the stable export command to create a v3 bundle.
Export and replay of v3 require a local native compiler and check the candidate's
declared headers and resources through a native compile on the current host
before publishing. A native compilation or dependency-report failure uses
exit code 6. The v1 and v2 workflow and receipt formats remain available.
[Verified local inputs](../package/local-registry-preparation-v1.md#verify-project-local-headers-and-resources)

Replay with `--workspace <build/directory> --build` builds the locked candidate
in the offline staging directory for the current host with the development
profile. Replay publishes the workspace, executable and
`build/review-build.json` together and prints the exact bytes of the receipt.
On Linux AMD64 GCC and Windows AMD64 MSVC the [v2 receipt](../../spec/cli/stable-registry-review-build-v2.schema.json)
records the exact source-only lock, native dependency digest and executable
digest independently. The reviewed lock never acquires host profiles.
Append `--release` immediately after `--build` for an optimized executable
and a [v3 receipt](../../spec/cli/stable-registry-review-build-v3.schema.json).
The same offline commands accept the new profile-bound receipt.
See [reviewed builds](../adr/0586-reviewed-build-evidence.md) for v1 replay
and migration. Standalone locked builds still require a matching native lock.

`fairyc review-bundle verify-build <review.zip> <receipt-sha256> --workspace <directory>`
verifies a copy of the published workspace against the received ZIP and a
trusted digest of the receipt. It needs the pinned SDK when the lock names one.
It verifies the locked sources, reviewed native input files and executable
offline without invoking a compiler. Success prints the target, executable
path and digest. Verification failures use exit code 7 with empty stdout.
[Historical v1 receipt schema](../../spec/cli/stable-registry-review-build-v1.schema.json)

Use the offline handoff when the recipient does not have the reviewed workspace.

```text
fairyc review-bundle pack-build <review.zip> <receipt-sha256> <build/handoff.zip> --workspace <directory>
fairyc review-bundle verify-handoff <handoff.zip> <receipt-sha256>
```

After replay with `--build`, pass the SHA-256 of the published
`build/review-build.json` from the replayed workspace to both commands.
Send that digest through a trusted channel. The ZIP includes the original
review, build receipt, source plan, lock, inputs used by the reviewed build
and the executable. Registry source archives travel inside the original
review. Pack verifies the capture before publishing to a new ZIP under
`build/` and prints the relative output path and receipt digest.

The recipient needs the handoff ZIP and access to the SDK pin in the lock,
when present. Verify restores the locked registry inputs in a temporary
workspace using the bundled archives and removes that workspace afterward.
It checks the same evidence as `verify-build` and prints the same fields on
success. It needs neither a network connection nor a native compiler. The
target in the report describes the packaged executable. Verification hashes
the executable bytes without running it or rebuilding for comparison. An
invalid invocation uses exit code 2, verification or publication failure uses
7 with empty stdout, and reporting failure uses 4.

## Experimental Linux ARM64 development preview

The Go CLI exposes explicit C11 emission, workspace builds and verified static
libraries for `aarch64-linux-gnu`. Linux ARM64 can execute the workspace
directly. Linux AMD64 can cross-build with the prefixed GCC and GNU binutils.
An ARM64 workspace build with `--locked --json` uses the workspace build
receipt, and `verify-library` accepts ARM64 bundles for offline verification.
`experimental build-lib --target aarch64-linux-gnu --cc gcc` accepts opt-in
`--cmake [--bundle-name <name>]` and `--cxx23` for fixed-width integers and
flat integer records under the ARM64 C ABI v1.
[Commands, supported ABI subset and verification](../abi/linux-arm64-preview.md)

## Experimental explicit remote package preparation

ADR 0498 admits `fairyc experimental fetch-packages [--offline]` in the Go Stage 0 CLI.
[Remote sources v1](../package/remote-sources-v1.md) owns exact `fairy.sources.json` pins,
HTTPS/hash/identity policy, bounded ZIP extraction, content-addressed archive cache, exclusive
publication, existing-tree refusal, output counts and exit codes. This is an explicit preparation
step for ordinary local manifest members. It never updates `fairy.lock` or implicitly downloads
during stable check/build/run/test. Registry resolution and range solving
are experimental.

The Windows Fairy-authored CLI admits both
`fairyc experimental fetch-packages` and its `--offline` variant. Both use the
caller's working directory and validate syntax before workspace access. Online
preparation downloads only absent cache blobs, with system-verified HTTPS, no
redirects/automatic authentication/cookies/proxy discovery, a 30-second whole-request
deadline and the remaining two-minute operation budget. SHA-256, ZIP and exact
package identity are validated before immutable cache or package publication.
Offline mode never falls back to transport; corrupt online cache blobs also fail.

Help aliases and invalid-argument diagnostics use shared Go CLI metadata. Success
prints the same package/download/cache-hit/install/reuse counts line as Go; exit
statuses are 0 success, 2 invocation, 7 preparation failure and 4 output failure.
Completed restoration may precede output failure. Candidate preparation errors
retain `package fetch failed:` and provide bounded stage/reason messages rather
than Go/OS error strings. Cleanup failures direct the caller to inspect leftovers.
See the [online Windows receipt](../ops/windows-candidate-remote-online-20261104.md).
Native Linux adapter selection/execution and distribution acceptance remain separate.

## Experimental explicit-file generics

Experimental explicit-file check/semantic-check, interpreter, C-emission, and native lowering also
accept language /14 scalar generic functions across explicitly supplied modules (ADR 0385). Their
source closure remains manifest-free: no implicit source discovery, SDK injection, package cache,
or package-coordinate claim is introduced. This does not enable generic source symbols in Atlas.

## C contract comparison

`fairyc ownership-diff <baseline-directory> <candidate-directory> --ffi [--module <module> --header <relative-header>] --json`
compares declared C signatures, ownership slots, dependent factories and
cleanup consumers. The optional pair checks both headers with GCC.
See [ADR 0594](../adr/0594-reviewed-releases-and-ffi-comparison.md).

## Workspace ownership explanation

The Go CLI supports [ownership traces](../adr/0589-ownership-traces-and-checked-edits.md)
with `fairyc explain ownership <file.fy>:<line>`. It checks the workspace
without publishing artifacts and selects a one-based root source line.
Append `--paths` to include representative FFI branches and exits.
A final `--json` includes paths and binding events with or without `--paths`.

For a root module, `fairyc experimental atlas-ownership <module> --json`
reads the current workspace without a C probe. Use
`fairyc ffi-check <module> --header <header> --ownership-report [--strict] --json`
to include a signature check on Linux AMD64 GCC. All three commands share
the [ownership review schema](../../spec/cli/ownership-review-v1.schema.json)
and [evidence rules](../adr/0592-ownership-path-evidence.md).
[Loop evidence](../adr/0593-loop-ownership-and-dependent-factories.md)
includes `break` and `continue` when an iteration leaves an owned handle pending.
Where available, `cleanupExits` lists ordered drops by return or propagation site.
See [native ownership](../language/0022-native-ownership.md) for evidence boundaries.

## Stable diagnostic explanation v1

`fairyc explain <diagnostic-code>` is a stable, source-independent lookup over
the reserved Stage 0 catalog. It accepts exactly one canonical uppercase `Edddd`, `Adddd`, or
`Vdddd` code. Success writes the exact catalog meaning, namespace category, and
`fairyc.diagnostic-catalog/v0 (provisional Stage 0)` to stdout. The command reads no source or
configuration, performs no directory scan, process execution, toolchain discovery, target probe,
network request, or write, and does not require the source root to exist.

Missing, extra, malformed, and unknown codes are invocation failures with stable code `2` and no
stdout. An explanation reserves a prototype meaning; it does not claim that the rule is implemented,
fixture-backed, or released. The exact three-line shape, code/category/catalog identities, and codes
0, 2, and 4 are stable; human meaning prose may improve without reassigning a code. JSON output,
listing, fuzzy search, localization, and repair guidance remain unimplemented.

## Stable target maturity report v1

`fairyc targets` is a stable, source-independent human report over the
validated values returned by `target.All()`. It accepts no arguments. For every target in canonical
ID order it writes the TargetSpec schema, admitted emission subset, independent `emittable`,
`conformant`, and `supported` yes/no states, and the sorted missing-evidence markers.

The command performs no source or configuration read, directory scan, executable lookup, toolchain,
SDK, sysroot, or WSL probe, process execution, network request, or write. It reports declared target
contracts rather than local host capabilities. The `x86_64-windows-msvc` entry therefore reports
LLP64 facts and missing evidence independently from the target-neutral MSVC host smoke. The block
grammar, canonical ordering, atomic output, final newline, and codes 0, 2, and 4 are stable. Target
rows and maturity evidence evolve under TargetSpec compatibility. JSON, filtering, target selection,
and local-toolchain availability remain outside v1.

## Native toolchain preflight

Run `fairyc doctor` from any directory to check whether the Go release CLI can
discover the toolchain it would use for a native build. The no-argument form uses the same target and compiler selection as `fairyc build`,
`fairyc run`, and `fairyc test --native`. It reads no project files or stdin and
writes no artifacts. It uses local toolchain discovery and version probes.

Windows AMD64 reports x64 MSVC and the selected Windows SDK. GNU Linux AMD64,
including supported WSL distributions, reports GCC or Clang and the glibc
version. The Linux compiler and libc must satisfy the
[native toolchain floor](../abi/linux-toolchain-v0.md). A successful preflight
confirms discovery. Use `fairyc build` and run the output to verify compilation,
linking, and execution.

### Target-specific doctor

Use `fairyc doctor --target <target-id> [--json]` to inspect one known target
without a project. RV64 Linux and freestanding experiments have a separate
[preview report](output-and-exit-codes.md#backend-checks-and-rv64-discovery).
For registered native-support profiles the JSON schema is `fairyc.doctor-target/v1`. The report
separates policy from tool availability.

| Field | Meaning |
| --- | --- |
| `host`, `target`, `targetHost` | Compiler process OS and architecture, requested ID, and required execution OS and architecture |
| `build` | `native`, `cross` or `unavailable` from this process host |
| `execution` | `native` or `target-host-required` for direct execution |
| `distribution` | `standard` or opt-in `preview` policy, independent of published downloads |
| `requiresPhysicalValidation` | Whether preview publication requires a physical host check |
| `compilerReady` | Compiler discovery and platform probe result. Success includes compiler and version, with libc or Windows SDK where available |
| `archiver`, `archiverFound` | Linux static archive tool and PATH lookup result on eligible hosts |

An unavailable build host, failed compiler probe or missing Linux archiver
returns 6 with the report and a diagnostic on stdout. A missing archiver
alone leaves application compilation available. Successful discovery returns
0. Invalid arguments or an unknown ID return 2, and output failure returns 4.
The command does not compile or execute a sample, infer physical hardware
from a guest process, or query a release service.

## Private workspace C transport

ADR 0335 removes `fairyc emit c --target <target-id> [--locked]` from the stable product surface.
That spelling now fails with code 2 and directs compiler developers to
`fairyc experimental emit-workspace-c --target <target-id> [--locked]`. The experimental command
requires one explicit `x86_64-linux-gnu` or `x86_64-windows-msvc` target and never infers the host.

The command uses the stable workspace/lock boundary and requires root `main::main fn() -> i32`.
Ordinary mode atomically refreshes a missing or stale canonical `fairy.lock`; `--locked` verifies it
without writing. Success writes exactly one deterministic, ANSI-free ISO C11 application unit to
stdout with no banner, receipt, JSON envelope, absolute path, or FY source text. No partial unit is
written for compilation or emission failures. An external stdout writer may accept a prefix before
returning an output error; that transport failure is code 4 and the byte stream cannot be rolled
back.

The output is the target-selected application unit consumed by the backend, but excludes the
separate runtime and dependency-closed standard-library support unit. It may contain external
references and is not a standalone build artifact. The command writes no source, header, object,
executable, cache, or build directory and performs no compiler, linker, SDK, sysroot, WSL, process,
or network probe. Whole-unit bytes and private symbols are deterministic for one exact compiler,
input, and target but are disposable transport rather than a cross-release C API.

Experimental command codes are 0 for success, 2 for invocation, entry, target, or backend-capability rejection, 3
for source diagnostics, 4 for internal or output failure, and 7 for manifest, workspace, graph, or
lock failure. An output failure may follow ordinary lock maintenance; `--locked` is the no-write
form.

## Implemented experimental compiler surface

The current Go prototype implements twenty-seven deliberately unstable developer commands:

| Command | Purpose | Output |
| --- | --- | --- |
| `fairyc experimental parse <file.fy>` | Parse one source-root-relative file and verify lossless syntax plus error-free AST lowering | `fairyc.experimental.parse/v0` JSON on stdout, defined by `spec/cli/experimental-parse-v0.schema.json` |
| `fairyc experimental check-syntax <file.fy>` | Check lexing, parsing, recovery, module identity, lossless reconstruction, and error-free AST lowering | Success line on stdout or human diagnostics on stderr |
| `fairyc experimental check-semantics <file.fy> [<file.fy>...]` | Resolve names, type-check declared effects and direct-call supersets, and analyze local safe-borrow, whole-resource, Region, and complete Stage 0 Result must-use Flow for an explicit module set in the implemented subset | Typed-HIR module and function counts on stdout, human source diagnostics on stderr, or an explicit unsupported-subset error |
| `fairyc experimental check <primary.fy> [--source <file.fy>]...` | Run syntax, semantic, Flow, MIR-lowering, and MIR-verifier stages over one explicit source closure without requiring an executable entry | One verified-MIR function and foreign-declaration count line, source diagnostics, or an explicit unsupported-subset error |
| `fairyc experimental check-workspace [--locked]` | Load the current directory's strict `fairy.toml`, explicit local members and sources, validate or refresh canonical `fairy.lock`, then run package-aware semantic and verified MIR | Deterministic instance/source/MIR counts and lock state, diagnostics, or prototype package failure code `7` |
| `fairyc experimental atlas-pack overview --package-uid <uid> --max-records <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1\|2\|3>] [--locked]` | Compile the manifest-owned workspace, select one exact unique package UID, and run the bounded current Atlas overview query | Canonical Context Pack v1 by default or explicitly selected generic-aware v2/aggregate-aware v3, with no trailing newline, free text, source body, host path, map-store write, or hidden numeric limit |
| `fairyc experimental atlas-pack show --package-uid <uid> --symbol <symbol-id> --direction <outgoing\|incoming\|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1\|2\|3>] [--locked]` | Compile the manifest-owned workspace, select one exact package and visible/full SymbolId, then retrieve bounded subject facts and filtered relations | Canonical Context Pack v1 by default or explicitly selected generic-aware v2/aggregate-aware v3, with the same no-newline, compiler-fact-only, no-store, and explicit-limit boundary |
| `fairyc experimental atlas-pack around --package-uid <uid> --symbol <symbol-id> --direction <outgoing\|incoming\|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-depth <depth> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1\|2\|3>] [--locked]` | Run deterministic package-local breadth-first traversal from one exact visible/full SymbolId under explicit direction, relation, depth, and size policy | Canonical Context Pack v1 by default or explicitly selected generic-aware v2/aggregate-aware v3, with explicit incompleteness and no inferred names, dependency joins, free text, or hidden limit |
| `fairyc experimental atlas-symbols list --package-uid <uid> --kind <kind> [--kind <kind>]... [--module <module>] [--name <identifier>] [--after <full-symbol-id>] --max-symbols <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--catalog-version <1\|2>] [--locked]` | Compile the manifest-owned workspace and page exact current declarations in full-SymbolId order with optional exact module/name filters; version 2 supports generic source identities | One canonical checksummed `fairyc.symbol-catalog-json/v1` value by default, or v2 when explicitly selected, with no newline, source body, fuzzy rank, guessed unique match, map-store path, or hidden limit |
| `fairyc experimental atlas-calls list --package-uid <uid> --symbol <symbol-id> --direction <outgoing\|incoming\|both> --max-packages <count> --max-calls <count> --max-output-bytes <bytes> [--catalog-version <0\|1\|2>] [--locked]` | Compile the workspace, join exact-current direct calls under explicit limits, and select a package-qualified declaration or, with version 2, one concrete implementation | One canonical checksummed call catalog in v0 by default, generic-aware v1, or cleanup-aware v2 |
| `fairyc experimental atlas-text source --package-uid <uid> --symbol <symbol-id> --origin workspace-authored --max-fragments <count> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-output-bytes <bytes> [--locked]` | Compile the manifest-owned workspace, resolve one exact current visible/full SymbolId, and select its workspace-authored declaration bytes under explicit count and byte policy | One canonical checksummed `fairyc.attributed-text-json/v0` value with no newline or host path; a text-budget exclusion is an explicit successful omission, while final-output overflow is atomic failure |
| `fairyc experimental atlas-text documentation --package-uid <uid> --symbol <symbol-id> --origin workspace-authored --max-fragments <count> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-output-bytes <bytes> [--locked]` | Compile the same workspace, resolve one exact current declaration plus its immutable frontend attachment sidecar, and select only exact marker-bearing `///` bytes | The same canonical attributed-text envelope with `declaration-documentation`, or a successful checksummed `kind-unavailable`, safety, or text-budget omission; no source scan, declaration body, map-format change, or host path |
| `fairyc experimental atlas-evidence show --package-uid <uid> --symbol <symbol-id> --direction <outgoing\|incoming\|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-selection-bytes <bytes> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-facts-bytes <bytes> --max-text-document-bytes <bytes> --max-output-bytes <bytes> [--bundle-version <0\|1>] [--locked]` | Compile the manifest-owned workspace once and compose exact-symbol compiler facts, declaration source, and attached documentation from the same retained exact-current state | One canonical checksummed `fairyc.atlas-evidence-json/v0` value by default, or v1 when selected, whose unchanged independently checksummed children retain `compiler-fact` versus `untrusted-text` authority and explicit component/final bounds |
| `fairyc experimental check-workspace-session --target <target-id> --max-requests <count> --cache-max-entries <count> --cache-max-bytes <bytes> --cache-max-artifact-bytes <bytes> [--locked]` | Keep one bounded process-local verified-MIR Session while a caller submits sequential versioned NDJSON check requests on stdin | One `fairyc.experimental.workspace-check-session/v0` JSON response per completed request, human diagnostics on stderr, and the last completed request's prototype exit code |
| `fairyc experimental check-workspace-cache --target <target-id> --cache-dir <build/path> --cache-max-entries <count> --cache-max-bytes <bytes> --cache-max-record-bytes <bytes> --cache-max-artifact-bytes <bytes> --cache-temp-max-age-seconds <seconds> [--locked]` | Run one package-aware semantic and verified-MIR check with explicit bounded cross-process stable package-compilation reuse keyed by the exact executable image | One `fairyc.experimental.workspace-cache-check/v0` JSON object, human diagnostics on stderr, or prototype invocation/package/internal failure |
| `fairyc experimental build-workspace --target x86_64-windows-msvc --profile <low\|optimized> --output <build/path.exe> [--locked]` | Compile the current local-exact workspace's root `main::main` through package-aware verified MIR and the closed Windows target pipeline | A no-overwrite `.exe`, target/toolchain/profile/lock receipt, or package, source, capability, toolchain, link, and artifact diagnostics |
| `fairyc experimental run-workspace --target x86_64-windows-msvc --profile <low\|optimized> [--locked]` | Compile and execute the same package-aware root entry as a temporary inspected Windows PE | `native workspace result: <i32>` with target/toolchain/profile/lock receipt, a canonical trap, or package/build diagnostics |
| `fairyc experimental build-workspace --target x86_64-linux-gnu --cc <gcc\|clang> --profile <low\|optimized> --output <build/path> [--locked]` | Compile the same package-aware root entry with an explicit Linux GNU compiler and private SDK vector linkage | One no-overwrite ELF under `build/` and a target/toolchain/profile/lock receipt, or package/build diagnostics |
| `fairyc experimental run-workspace --target x86_64-linux-gnu --cc <gcc\|clang> --profile <low\|optimized> [--locked]` | Compile and execute that Linux entry in a temporary ELF with a private one-byte trap channel | `native workspace status: <0..255>` with target/toolchain/profile/lock receipt, a canonical trap, or package/build diagnostics; program output is currently rejected |
| `fairyc experimental emit-workspace-c --target <target-id> [--locked]` | Inspect the current executable workspace's target-selected private C11 bootstrap transport without invoking a toolchain | Exactly one same-version deterministic application unit on stdout, or package, source, capability, target, lock, and output diagnostics |
| `fairyc experimental emit-workspace-cxx --target <target-id> [--locked]` | Emit experimental C++23 directly from verified workspace MIR for Linux GNU or Windows MSVC on x86-64, including direct C calls with the admitted fixed-width integer signatures | One deterministic source unit on stdout for the admitted subset. A subset failure reports the source byte span when available and leaves stdout empty |
| `fairyc experimental target-spec <x86_64-linux-gnu\|x86_64-windows-msvc>` | Inspect one known host-independent target description without resolving a local toolchain | Deterministic `fairyc.target-spec/v0` JSON on stdout, defined by `spec/cli/experimental-target-spec-v0.schema.json` |
| `fairyc experimental emit-c <entry.fy> [--source <file.fy>]...` | Lower one explicit FY module closure in the admitted constrained-C subset through verified MIR and emit the provisional transport without invoking a toolchain | Exactly one deterministic C11 translation unit, with an explicit POSIX.1-2008 typedef profile only when required, on stdout; source-set diagnostics or capability errors on stderr |
| `fairyc experimental why-emitted <entry.fy> --symbol <name> [--source <file.fy>]...` | Explain why an internal function is retained by the same constrained C emission path | One `fairyc.why-emitted/v1` JSON object on stdout |
| `fairyc experimental why-emitted --workspace --target <target-id> --symbol <name> [--locked]` | Explain retention in the target-selected workspace emitter | One `fairyc.why-emitted/v1` JSON object on stdout |
| `fairyc experimental scip` | Export verified definitions and references from a locked local workspace | One binary SCIP index on stdout |
| `fairyc experimental build <entry.fy> [--source <file.fy>]... --cc <clang\|gcc> --profile <low\|optimized> --output <build/path>` | Compile and link one explicitly closed verified program in that constrained subset for the host `x86_64-linux-gnu` profile with an explicit C compiler, optimization profile, and ignored output path | A no-overwrite executable below `build/` plus one relative-path receipt, or source-set, capability, toolchain, link, or artifact diagnostics |
| `fairyc experimental build-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low\|optimized> --output <build/path.exe>` | Emit one explicitly closed FY module set through the provisional Windows MSVC C profile, automatically link exact proven SystemHeap, Buffer, Arena, owned-text, CStr, and UTF-8 validation dependency closures when called, resolve local x64 MSVC, and retain one target-labelled PE | A no-overwrite `.exe` below `build/` plus one `x86_64-windows-msvc` receipt, or source-set, target-subset, support-link, toolchain, compile, link, or artifact diagnostics |
| `fairyc experimental run-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low\|optimized>` | Compile the same explicitly closed Windows target module set, validate the temporary PE and Microsoft x64 unwind structure, execute it with bounded captured output, and remove it | `native result: <i32> (x86_64-windows-msvc, msvc <version>, <profile>)`, a canonical trap, or source-set, target-subset, support-link, toolchain, compile, link, structure, or execution diagnostics |
| `fairyc experimental exec-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low\|optimized>` | Compile the same explicitly closed Windows target module set, execute it with separated bounded streams, and behave as the program process | Exact program stdout and stderr plus the program's unsigned-preserved 32-bit Windows exit status; compiler or execution failures still use CLI diagnostic codes |
| `fairyc experimental build-host <entry.fy> [--source <file.fy>]... --profile <low\|optimized> --output <build/path.exe>` | On Windows/amd64, compile one explicit target-neutral FY module closure with locally discovered x64 MSVC and retain its PE without declaring a Windows target ABI | A no-overwrite `.exe` below `build/` plus a host-smoke receipt, or source-set, capability, toolchain, compile, or artifact diagnostics |
| `fairyc experimental run-host <entry.fy> [--source <file.fy>]... --profile <low\|optimized>` | On Windows/amd64, compile and execute one explicit target-neutral FY module closure with locally discovered x64 MSVC without declaring a Windows target ABI | `native result: <i32> (windows/amd64 host-smoke, msvc <version>, <profile>)`, a canonical trap, or source-set, capability, toolchain, compile, or execution diagnostics |
| `fairyc experimental run <entry.fy> [--source <file.fy>]...` | Run one explicitly closed verified-MIR module set in the scalar, tagged, whole-resource, and implemented Region subset whose entry module declares `main() -> i32` | `result: <i32>` on stdout, a canonical trap category on stderr, source-set diagnostics, or an explicit unsupported-subset error |

These commands treat the current directory as their temporary source root. `parse` and
`check-syntax` accept exactly one relative regular file; `check-semantics` accepts one or more
explicit relative regular files under bounded file-count and aggregate-byte budgets. All reject root
escape including escaping symbolic links and read no more than the current implementation budget.
The final input component must itself be a regular file, not a symlink. Admission checks
the opened handle against the inspected identity; Linux opens nonblocking so a FIFO
replacement cannot stall before that check. Package-cache directory reads use the same
opened-identity admission with a directory-only, nonblocking Linux open.
Their spelling and numeric exit codes are prototype-only.
Explicit source-closure program commands accept one positional entry plus repeatable `--source`
values under the same 64-file and aggregate-byte ceilings. They analyze only that explicit FY set,
require source-root-relative module identity, and perform no source discovery. The flag never
denotes a C, object, archive, library, or linker input. Workspace commands instead accept no source
arguments and use the bounded manifest-owned source closure described below.

`experimental check-workspace` accepts only optional `--locked`. It loads only the current source
root, explicit members, and their complete sources. Ordinary mode replaces `fairy.lock` only when
missing, invalid, or byte-different; `--locked` requires an exact match and never writes. It selects
the exact compiler-bundled SDK only for actual `std::*` imports but selects no target, backend,
toolchain, persistent cache, or executable.

`experimental atlas-pack overview` uses the same manifest-owned workspace and lock boundary, then
selects exactly one package by its unique manifest-v1 UID. Package UID, maximum records, query
selection bytes, and final output bytes are all mandatory; only `--locked` is optional. Canonical
positive decimals are capped at 65,536 records and 1,073,741,824 bytes for each byte class.
Overview fixes its unused relation and depth budgets to zero. The command hashes the running
compiler image, produces current package maps, and writes exactly one canonical compiler-fact
Context Pack to stdout without a newline. It writes no map store, source, artifact, cache, or default
path and starts no toolchain, process, watcher, daemon, network request, or model call. Free text and
pack decoding remain unavailable.

`experimental atlas-pack show` and `experimental atlas-pack around` reuse that exact workspace,
compiler-identity, current-partition, package-UID, output, lock, and failure boundary. Both require a
canonical visible or full SymbolId, one explicit outgoing, incoming, or bidirectional direction, one
or more implemented relation kinds, positive record/relation/selection/output limits, and no hidden
defaults. Relation filters reject duplicates and are canonicalized. Counts are capped at 65,536 and
byte classes at 1,073,741,824. `show` fixes depth to zero and rejects `--max-depth`; `around` requires
a canonical decimal depth from zero through 64. Full IDs are accepted for collision-checking lookup,
while the canonical pack records the matched visible ID. These package-local commands retain filter,
dependency-map, incoming-package-map, and caller-budget omissions. They perform no name or fuzzy
search, dependency-map join, workspace-wide reverse indexing, source-text import, or safe-change
inference. Callers obtain exact IDs separately through `experimental atlas-symbols list`.

All three `experimental atlas-pack` queries additionally accept `--pack-version 1|2|3` exactly once.
The default and explicit `1` retain existing output. Version `2` uses generic-aware compilation and
exact-current v2 maps, retaining original declarations, separate implementation facts, generic
interface identity, and template uncertainty in Context Pack v2. Documentation/source arrays remain
empty and package-local relations remain unjoined. Version `3` uses aggregate-aware
preparation and exact-current v3 maps, preserving concrete fields and cleanup ownership
separately from original declarations; see `docs/atlas/context-pack-v3.md`. Other commands
do not inherit this flag.

`experimental atlas-symbols list` shares that exact workspace/compiler/currentness preparation. It
requires one or more exact declaration kinds and explicit symbol, selection-byte, and final-output-
byte limits. Optional module matching is exact. Optional `--name` accepts a nonempty
`::`-separated path of ASCII Stage 0 identifiers of at most 512 bytes, including `Cell::get`,
and matches declaration names byte-for-byte and case-sensitively.
Same-name declarations in different modules or kinds remain separate records; zero matches are a
successful complete empty catalog. Continuation accepts only a canonical full SymbolId returned by
the same module/name/kind-filtered current catalog. The command writes no `.fymap`, cache, or catalog
file and performs no normalization, prefix, substring, or fuzzy search. Ordinary mode may refresh
`fairy.lock` before a later filter or budget failure; locked mode is exact and no-write.

`experimental atlas-symbols list` additionally accepts `--catalog-version 1|2` exactly once.
The default is `1`, preserving existing output. Version `2` compiles ordinary or explicit scalar
generic declarations through the shared uncached workspace compiler and emits the separate
`fairyc.symbol-catalog-json/v2` contract from exact-current v2 maps. It lists original declarations,
including unused templates, once each; concrete implementations do not become catalog entries.
No other Atlas command is switched by this flag. Missing, duplicate, or noncanonical version values
are invalid invocation errors before workspace loading.

`experimental atlas-calls list` prepares that workspace once but consumes the separate exact-current
`WorkspaceCallIndex`, not the package-local Context Pack query. Package UID, canonical visible or
full SymbolId, outgoing/incoming/both direction, positive package and call construction limits, and
a positive final-output limit are mandatory. `--locked` and `--catalog-version 0|1|2` are optional. Counts are capped at
65,536 and final bytes at 1,073,741,824. The complete supplied package set must close every direct
dependency and fit both construction limits before selection; exhaustion is code `2` with no partial
catalog. A valid subject with no selected calls succeeds with `calls: []` and `complete: true`.
Output is one canonical no-newline `fairyc.workspace-call-catalog-json/v0` envelope containing only
package-qualified symbols, exact relative span identity, compiler certainty/provenance, construction
budget and usage, selected calls, and an integrity checksum. The command writes no map store,
catalog file, source, cache, artifact, or default path and performs no traversal, indirect-call
recovery, other relation join, impact analysis, name search, toolchain, process, network request, or
model call. Ordinary mode may refresh the lock before a later join, selector, or output failure;
locked mode is exact and no-write.

Call catalog version `0` is the unchanged default. Explicit version `1` uses the shared uncached
generic-aware compiler and exact-current v2 maps/joins. The v1 output preserves concrete source and
target implementation IDs alongside original declaration SymbolIds. The selector is still a
declaration ID, obtainable from `atlas-symbols list --catalog-version 2`; it does not select a
runtime path. Missing, duplicate, or noncanonical version arguments fail before workspace loading.

Version `2` uses v3 maps and includes calls from concrete resource cleanup bodies.
Select a single implementation with `--symbol <SymbolId>#<specialization-id>`.
The output identifies it in `subject.specialization` and matches the implementation
on the requested incoming or outgoing endpoint. See the
[v2 catalog contract](../atlas/workspace-call-catalog-v2.md).

`experimental atlas-evidence show` accepts `--bundle-version 0|1` once. Default and explicit `0`
retain the existing v0 composition. Version `1` uses generic-aware compilation, exact-current v2
queries, Context Pack v2 facts, and unchanged attributed-text v0 children. It preserves original
declaration IDs, separate implementation facts, text authority, and all component/final limits.
See `docs/atlas/evidence-bundle-v1.md`. `--pack-version` remains unavailable on this command.

`experimental atlas-text source` and `documentation` use generic-aware compilation and exact-current
v2 query preparation but emit the unchanged attributed-text v0 artifact, never a Context Pack.
Their subjects remain original source declarations, including unused generic templates, not
concrete implementations; repeated specialization does not duplicate text. Ordinary output remains
byte-identical and all text remains non-authoritative. Package UID,
canonical visible or full SymbolId, exact origin `workspace-authored`, maximum fragment count,
per-fragment bytes, aggregate text bytes, and final output bytes are mandatory; only `--locked` is
optional. There are no inferred defaults, name search, SDK-text admission, or redundant kind flag:
action `source` fixes `source-excerpt`, while `documentation` fixes
`declaration-documentation`. Count is capped at 4,096, fragment bytes at 8,388,608, aggregate
text bytes at 67,108,864, and final output bytes at 1,073,741,824; fragment bytes cannot exceed
aggregate text bytes. A selected fragment that exceeds a text budget produces a successful
checksummed `fragment-byte-limit` omission with no text. A declaration without attached
documentation similarly produces successful `kind-unavailable` with zero text bytes. An unknown
exact symbol or a final envelope that exceeds its output budget is code `2` with no stdout. Ordinary
mode may maintain the lock before such a later failure; locked mode verifies it without writing.
The commands reopen no
source path, accept no encoded input or output path, and start no toolchain, process, network
request, model call, or persistent store.

`experimental atlas-evidence show` reuses that same exact workspace preparation once, then invokes
the owning Context Pack v1 source, attributed-text source, and attributed-text documentation encoders
for one exact symbol. It requires package UID, visible/full SymbolId, direction, at least one exact
relation kind, positive record/relation/selection limits, positive fragment/text limits, positive
facts and per-attributed-document limits, and a positive final bundle limit; only `--locked` is
optional. Counts are capped at 65,536, fragment bytes at 8,388,608, aggregate text bytes at
67,108,864, and all document/final byte classes at 1,073,741,824. The fixed one-fragment text budget
and `--max-text-document-bytes` apply independently to source and documentation. The compact wrapper
labels itself `none`, facts `compiler-fact`, and both text children `untrusted-text`; it grants no
permission or authenticity. Successful text omissions remain inside their child, while query,
component-document, and final-envelope overflow reject the whole output. There is no `overview`,
`around`, default, name search, decoder, bundle store, dependency/generated text, token estimate,
model call, or Context Pack text mutation.

`experimental check-workspace-session` exposes that workspace check through one foreground
process-local Session. It requires an explicit known target and caller-selected positive cache entry,
retained-byte, artifact-byte, and request-count limits. The command provides no cache defaults; its
hard safety ceilings are 256 requests, 65,536 entries, 1,073,741,824 retained bytes, and
1,073,741,824 artifact bytes, and one artifact may not exceed the total byte limit. It starts no
watcher, daemon, socket, network request, toolchain, backend, or concurrent worker.

Each stdin line is one UTF-8 object from
`spec/cli/experimental-workspace-check-session-v0.schema.json` with exact
`schemaVersion: "fairyc.experimental.workspace-check-session/v0"`, `kind: "check"`, and a contiguous
`sequence` beginning at one. Lines are limited to 1,024 bytes. Duplicate, unknown, missing, mistyped,
out-of-order, malformed, trailing, and oversized input terminates before that request with code `2`.
Every accepted request reloads the current manifest-owned workspace and performs ordinary lock
refresh or exact no-write `--locked` verification before checking through the shared Session.

One compact `kind: "check-result"` response line reports the same sequence, status and per-request
exit code, lock state, workspace/MIR/diagnostic counts, cache path counts, retained entries and bytes,
and cumulative verified hits. It includes no source text, source path, artifact, or host tool path.
Source diagnostics and package failures remain recoverable requests and the next input may repair
them. Internal, stdin-read, and stdout-write failures terminate. EOF or the explicit request bound
ends a nonempty session with its last response's exit code; EOF before any request is code `2`.
This is an unstable sequential compiler-process protocol, not a stable JSON mode, LSP, watcher,
concurrent service, persistent cache, or performance claim.

`experimental check-workspace-cache` is a separate one-shot process contract. It accepts no source
arguments or stdin protocol. Target, ignored `build/` cache directory, entry count, retained bytes,
record bytes, artifact bytes, and abandoned-temp age in seconds are all explicit. Numeric values are
canonical positive decimals; the hard ceilings are 65,536 entries, 1,073,741,824 bytes for each byte
class, and 31,536,000 seconds. Artifact bytes cannot exceed record bytes; record bytes cannot exceed
retained bytes. The executable's complete SHA-256 bytes supply the compiler-build key member.

The persistent entry/retained-byte allowance covers the combined published records
in ordinary `v1`, `generic-v0/v1` and `storage-transfer-v0/v1` below the selected
cache directory. Opening a store or publishing a record collects oldest records
across those namespaces. Retained-entry/byte counters report that combined set;
lookup and operation counters remain namespace-local. Unexpired temporary files,
unknown formats and unrelated files are preserved and excluded. Concurrent writes
may temporarily exceed the allowance until collection converges; this is not a
peak-disk reservation. See [ADR 0427](../adr/0427-shared-persistent-cache-retention.md).

Success writes exactly one object from
`spec/cli/experimental-workspace-cache-check-v0.schema.json`. It includes the relative cache path,
target, executable identity, lock/workspace/MIR counts, verified cache outcome, retained entries and
bytes, record hit/miss/rejection/eviction counters, verified hits, and distinct skipped versus failed
stores. It includes no source text, absolute path, artifact bytes, or toolchain path. Any miss,
corruption, incompatible schema/build/package/interface, or incomplete stable package set falls back
to ordinary lowering. A verified result survives a failed cache write and reports `storeFailed`;
failure to initialize the explicitly requested cache is a package failure. The command starts no
daemon, watcher, network request, toolchain, backend, or concurrent worker and makes no speed claim.

`experimental build-workspace` and `experimental run-workspace` reuse that exact workspace, SDK,
lock, semantic, Flow, MIR, and diagnostic path. They accept no positional entry or repeated source:
the entry is the root package's exact build-local `main::main`, and it must be `fn() -> i32`.
Both require the declared `x86_64-windows-msvc` target plus an explicit low or optimized profile.
Build additionally requires a canonical no-overwrite `.exe` path below the current root's ignored
`build/` directory. Run retains no artifact, rejects program output, and consumes the same
compiler-private trap token as stable workspace run so every normal `i32` remains distinct from a
trap. Both use ordinary lock
refresh unless `--locked` requires a valid exact no-write match. They perform no registry access,
version solving, source download, environment expansion, WSL invocation, persistent cache write, or
user linker-input discovery. The checked-in `examples/workspace_quickstart` proves one direct local
dependency and native result 42; configurable entries, multiple binaries, and program stream forwarding
remain deferred; stable check/build/run have separate closed spellings.

`experimental check` uses the same repeated-`--source` closure syntax and limits, but its first file
is a primary source rather than an executable entry. It requires no `main`, runs no interpreter or
backend, selects no target, resolves no toolchain, and writes no artifact. It accepts verified
foreign calls because it proves MIR structure rather than host executability. Its success counts are
provisional compiler-IR observations and may include compiler-private functions.
The JSON report includes relative path, byte length, module identity, token kinds, CST node kinds,
half-open byte spans, child indexes, and structured diagnostics. It excludes source text, token
text, cooked literal values, and absolute local paths. When bounded loading detects more bytes than
the implementation limit, `truncated` is true and `byteLength` is a lower bound rather than a
claimed full-file size.

`experimental target-spec` accepts exactly one known target ID and performs no source loading,
directory scan, executable lookup, SDK discovery, sysroot probing, or network request. Its JSON
contains target-semantic identity, layouts and classifier identities plus explicit maturity
evidence. It contains no local tool path. Unknown, missing, or extra IDs are invocation failures
and emit no partial JSON. The reported constrained-C emission subset does not make the target
`emittable`, `conformant`, or `supported`.

`check-semantics` never scans directories or follows an import to discover another source file. Each
imported module must be included explicitly. Duplicate paths and input sets beyond the prototype
budgets are rejected before semantic analysis. Syntax outside the implemented semantic subset
returns a capability error and never counts as a successful check.
Resource declarations preserve ordered resolved fields in typed HIR. A nonempty user `drop` body
becomes a compiler-private typed function linked from its resource. Its declared effects are checked
inside the glue and at every compiler-scheduled cleanup edge; moving the complete resource transfers
the obligation without charging the sender.

`experimental run` does not invoke a backend, linker, runtime, or host subprocess. It runs one
positional entry plus zero or more repeated `--source` files through parser, semantic analysis, Flow,
MIR lowering, the MIR verifier, and the bounded MIR interpreter. The closure uses the same 64-file,
per-file, aggregate-byte, duplicate, containment, and no-discovery rules as the Windows target
commands. The entry is the positional file module's zero-argument `main() -> i32`; boolean
`if`, `!`, comparisons, source-level `&&` and `||` short-circuiting, scalar `while`, scalar tagged
values, resource construction and field reads, whole-root and tagged-payload moves, resource-bearing
built-in `Option` and `Result` values, ordered resource reassignment, consuming-close ownership,
nearest-loop `break` and `continue`, lexical Region placement and reset on fallthrough, direct
return, Result propagation, nested, break, and continue exits from a direct `ref mut` Arena local,
cleanup drop events, checked `i32` negation, addition,
subtraction, multiplication, division, remainder, matching-type bitwise operations, and signed or
unsigned right shift are
executable. Effect-bearing drop contracts are accepted, but the interpreter does not emulate their
host filesystem, console, network, process, clock, environment, or random operations. The bounded interpreter reports its stable `step-limit` capability rather than hanging
or reclassifying it as a language trap. Interpreter-fixture byte hooks are not available from this
command and matching function names do not activate them. Host I/O and arguments remain outside the
current interpreter subset. Matching-type left shift reaches the interpreter
only through verified width and representability checks and reports `invalid-shift` before
`integer-overflow` when both conditions could apply.

`experimental why-emitted` uses the same source set and C emitter as
`emit-c`. Select an internal function by its module-qualified source name,
full MIR name, or an unambiguous final name segment. For example,
`--symbol 'main::Token::cleanup'` selects the cleanup function generated for
`Token` in module `main`. Its full MIR name is also accepted. The report includes
the entry, selected name, an `emitted` boolean, and one deterministic
discovery path. Steps are labeled `call`, `callback`, `closure`, or
`drop`. The entry and known unused functions have empty paths.
Unknown, ambiguous, and foreign names fail with exit code 2. The report
describes the emitter's reachability pass. It does not predict runtime call
order or linker retention.

The `--workspace` form resolves the same root entry and package closure as
`emit-workspace-c`. It takes the same target and lock options, including the
same SDK storage admission. Full MIR names in its report include a build-local
package prefix when present. If the same source name matches in several packages,
pass the full MIR name from the same workspace. This mode emits only the explanation to
stdout and requires no native toolchain.

`experimental emit-c` shares the same explicit source closure, semantics, Flow, MIR-lowering,
verifier, and zero-argument entry-module `main() -> i32` path, then invokes only the constrained C emitter.
It writes raw C11 to stdout with no banner or metadata and writes no repository file. It does not
parse the generated C, invoke Clang or GCC, link the test runtime, execute a program, or establish an
`emittable`, `conformant`, or `supported` target. `Option<i32>` and `Result<i32, i32>` use private
compact tagged structs. Other built-in tags whose payloads are canonical Fairy copy scalars or
admitted inert structs use target-laid-out private numeric structs. Direct nonempty all-`i32`
resources over Fairy copy scalars or raw pointers with empty or pure nonempty drop bodies and built-in
resource-bearing tags whose payloads are exactly `i32` or direct admitted resources use private
numeric structs whose size, alignment, and field offsets are asserted against target-layout results.
Restricted user enums use private numeric tags and private union payload storage. Payloadless and
named-field variants, exact exhaustive shallow switching, and admitted scalar/raw-pointer/flat-struct
or acyclic inert-enum payload fields are supported. Direct copy-scalar and acyclic inert-aggregate
`Option` and `Result` fields are also supported in private structs and user enums; nested-tag,
array-, borrow-, raw-pointer/C-scalar-, and resource-bearing tagged fields, recursive graphs, and
public tagged layout fail closed.
Nonempty source `@repr(C)` structs over `u8`, `i32`, `u32`, `usize`, exact C scalars, admitted raw
pointers, and acyclic nested `@repr(C)` records preserve their public C tag and field names, emit
dependencies before users, and receive target-computed layout assertions. Namespace-aware guards
first reject applicable C implementation-reserved forms, generated-header macros, and
backend-owned names while retaining `_lowercase` members and the closed `fy_std_` paths. The same records may be
foreign results by value; foreign aggregate parameters remain rejected. An exact direct-
local `ref T -> ptr T`, `ref mut T -> ptr T`, or `ref mut T -> ptr mut T` cast inside `unsafe` lowers to verified
raw-address MIR and generated C `&local`; the exact `ref mut ptr mut void` output slot is included. Native integer pointer
access and arithmetic follow [ADR 0595](../adr/0595-unsafe-raw-integer-access.md) and [ADR 0596](../adr/0596-native-pointer-arithmetic.md).
Unsafe `ptr_to_addr`, `ptr_from_addr` and `ptr_with_addr` follow [ADR 0597](../adr/0597-native-pointer-addresses.md).
Unsafe `ptr_cast<T>` between integer and void pointers follows [ADR 0598](../adr/0598-native-pointer-casts.md).
Borrowed byte slice operations and unsafe memory intrinsics follow [ADR 0599](../adr/0599-memory-intrinsics.md).
Unaligned access, byte swaps and checked endian reads follow [ADR 0600](../adr/0600-unaligned-memory-and-endian-reads.md).
Unsafe volatile access, MMIO and compiler barriers follow [ADR 0601](../adr/0601-volatile-and-mmio.md).
Native Linux x86-64 inline assembly follows [ADR 0604](../adr/0604-inline-assembly.md).
Native SIMD selection and the interpreter subset follow [ADR 0603](../adr/0603-simd-intrinsics.md). Nested
tags, empty or non-`i32` resources, partial
initialization, user drop effects, Region, retained safe borrows, unsupported raw access,
arbitrary casts, by-value aggregate parameters, complete runtime, and general standard-library lowering fail with the provisional capability
code. The closed native fixture `drop-trace-v0` profile is not selectable through the CLI and its
observer declaration, calls, site metadata, and stderr protocol never appear in this output. The
native runner's `address-undefined-o1` sanitizer mode is likewise validation-only and cannot be
selected by `emit-c` or `build`.

`experimental build` consumes that same C unit, binds the embedded scalar runtime plus the minimal
dependency-closed provisional standard-library C source selected by actual called link names, and uses
the shared constrained-C driver. It requires Linux/amd64 with glibc and the explicitly selected
`clang` or `gcc` from `PATH`; `low` fixes `-O0` and `optimized` fixes `-O2`. There is no compiler,
profile, target, or output default. The output must be a canonical forward-slash path below the
ignored source-root `build/` directory. Absolute, drive-relative, UNC, traversal, mixed-separator,
overlong, platform-reserved, and escaping symbolic-link paths fail closed. The command stages and
flushes the executable under the destination directory, promotes it without replacing an existing
path, and removes ordinary staging residue. Successful link/rename is the publication commit
point. If staging cleanup fails afterward, the command reports that error and retains the final
output; it must not delete that path, which may already belong to another publisher. Cancellation
observed before publication prevents promotion and attempts staging cleanup. Cancellation after
publication likewise reports failure without removing a complete final output. Persistent cleanup
errors can leave an owned temporary file for later inspection.

The internal Go publication entry optionally accepts caller context and staging/promotion/removal
operations. Defaults retain Background, random exclusive staging, host link/rename and removal;
the existing required caller signatures remain unchanged. Staging injection controls random-name
generation and file creation together. Cancellation checks are cooperative between I/O operations.
No new CLI flags or timeouts are introduced. The command emits no `.c` file, object, cache entry,
manifest, package state, or network request. The provisional executable is not a supported target artifact or
a stable `fairyc build` result. It is uninstrumented and does not link the native differential
drop recorder or sanitizer runtimes.

`experimental run-host` and `experimental build-host` are separate Windows/amd64 developer smokes,
not target selections. They discover x64 MSVC and a complete Windows SDK locally and compile with C11
warnings-as-errors plus a static C runtime. `run-host` executes and removes a temporary PE;
`build-host` requires a canonical `.exe` path below the ignored source-root `build/` directory and
uses the same no-overwrite staging and promotion boundary as the Linux experimental build. Both
accept only explicit FY source inputs and reject foreign symbols, provisional standard-library
linkage, `@repr(C)`, exact `c::*` scalar use,
and foreign calls or results so this target-neutral lane cannot silently borrow the distinct
`x86_64-windows-msvc` target profile, its provisional standard-library slice, or its partial
layout/ABI evidence. Neither
uses WSL or inherits a Developer Command Prompt, and a retained host-smoke PE is
not a supported distribution artifact or Windows conformance evidence.

`experimental build-target` is the first command that consumes the declared Windows TargetSpec
instead of borrowing the Linux emission profile. The current closed subset admits ordinary scalar
programs and target C-scalar declarations that the Windows profile actually provides. Emitted
`c::long` assertions require the four-byte LLP64 layout while `c::ssize_t` fails as unavailable
before C is emitted. Exact `fy_std_system_heap_allocate_v0`,
`fy_std_system_heap_deallocate_v0`, `fy_std_buffer_initialize_v0`,
`fy_std_buffer_reserve_v0`, `fy_std_buffer_append_v0`,
`fy_std_buffer_resize_zeroed_v0`, `fy_std_buffer_truncate_v0`,
`fy_std_buffer_clear_v0`, `fy_std_buffer_drop_v0`,
`fy_std_arena_initialize_v0`, `fy_std_region_begin_v0`,
`fy_std_region_allocate_zeroed_v0`, `fy_std_region_copy_bytes_v0`,
`fy_std_region_reset_v0`, `fy_std_arena_drop_v0`, and
`fy_std_cstr_validate_v0`, `fy_std_string_copy_v0`, `fy_std_string_as_view_v0`,
`fy_std_string_append_v0`, `fy_std_string_drop_v0`, `fy_std_cstring_from_text_v0`,
`fy_std_cstring_as_view_v0`, `fy_std_cstring_drop_v0`,
`fy_std_string_copy_storage_v0`, `fy_std_string_append_storage_v0`,
`fy_std_string_drop_storage_v0`, `fy_std_cstring_from_text_storage_v0`,
`fy_std_cstring_drop_storage_v0`, and `fy_std_text_utf8_valid_v0` calls select
project-owned SystemHeap/Buffer/Arena/text-view/owned-text C components and scalar runtime. Buffer,
Arena, and owned text close over their declared dependencies and every component is emitted once in
deterministic order. Windows x64 SystemHeap admits fundamental
alignment through 16 bytes. Every other foreign symbol and unproven standard-library component
fails before toolchain discovery. One positional entry and zero or more repeated `--source` FY files
form an explicit closure of at most 64 files under the current source root and existing aggregate
byte limit. Duplicate normalized paths, source-root escape, module/path drift, unresolved imports,
and a missing entry fail before emission; no source discovery occurs. Companion objects, user linker inputs, debug/PDB output
contracts, and distribution packaging remain closed. The command accepts only the exact Windows
target ID, low or optimized profile, and a canonical no-overwrite `.exe` path under `build/`; it
does not use WSL. The checked-in target example observes the Arena generation/active/pointer
lifecycle but cannot dereference the returned storage, so it does not independently prove zeroed
payload bytes, copied placement, failure handling, or safe lexical Region lowering. It also executes
String and CString success lifecycles plus direct CStr validation, but observes only statuses,
lengths, alignment, pointers, and normalized drops; returned bytes, terminator contents, rollback,
and safe ownership remain outside that raw target example. A separate explicit two-source
`examples/owned_text/` build uses only safe entry calls over the storage bridges, executes at both
profiles in the configured Windows smoke, and still does not establish stable `std::text`, layout,
or borrowed-view contracts.

`experimental run-target` accepts the same explicit FY source closure but no output path, foreign companion input, linker option, ambient target,
or compiler override. It shares `build-target` lowering, exact standard-library resolution, local
MSVC discovery, object inspection, PE inspection, and unwind inspection before execution. The
temporary executable must produce no stdout or stderr; ordinary results outside the reserved
product-trap status range preserve signed `i32` exit bits, while that reserved range maps to
canonical categories and exit code `5`. This experimental command cannot distinguish equal normal
results from traps. Temporary
files are removed by the driver. This is direct target execution, not target support, installation,
distribution, or self-hosting.

`experimental exec-target` accepts the same required source, target, and profile values and the same
closed compiler/linker inputs, but it is the program-facing sibling rather than an inspection
receipt. It forwards captured stdout and stderr to their matching CLI streams without adding a
banner, preserves the program's full 32-bit Windows process status as its own status, and emits no
native-result or trap receipt. The two streams share one 64 KiB capture limit and have no declared
cross-stream ordering. Toolchain, compilation, structure, timeout, capture-limit, and CLI output-
write failures remain compiler failures rather than program statuses. The current source-callable
slice exposes only unsafe `fy_std_windows_stdout_write_all_v0`; stdin, stderr writes, arguments,
and Unicode console policy remain absent. Compiler-bundled safe `std::io` belongs to manifest-owned
workspace build/run and is not injected into this explicit-source target command.
The checked-in output example confines that raw call to a safe local `ref str` helper, supplies the
length through the view's `usize` byte-count `.len`, and verifies status plus completed progress.
The raw declaration, wrapper, and `main` propagate `@effects(console)`; `unsafe` remains an
independent support-module boundary. `main` contains no raw pointer, foreign call, or `unsafe`, and a safe `ref u8[]` helper separately
proves byte-view internal-call transport.

For the admitted foreign-call slice, `emit-c` writes a plain external prototype and call using the
declaration name by default or its single validated `@link_name` string. Compatible mappings to one
external symbol coalesce and conflicting signatures fail closed.
The exact C-scalar slices emit C `int`, LP64-sensitive `long`, `<stddef.h>` `size_t`, or target-specific POSIX.1-2008
`<sys/types.h>` `ssize_t`, target assertions, and a typed local between foreign producer and
consumer calls. `ssize_t` additionally fixes `_POSIX_C_SOURCE 200809L` before headers and preserves
negative values. They do not accept literals or operators, do not
accept raw pointers to C scalars, and do not alias the types to coincidentally sized Fairy integers.
The exact internal SystemHeap, Buffer, Arena/Region, text-view, CStr, String, CString, Linux File
open/read/write-all/sync/close, and Windows File open/read/write-all/sync/close/drop symbols
exercised by native source probes form a closed project-owned allowlist; the `fy_` prefix does not
become generally callable. The backend records sorted unique link names used by call terminators;
declarations without calls select no library component. `build` resolves the exact project-owned
subset through one shared symbol/component contract and links only its dependency closure. It still
supplies no user companion source, object, library, search path, or arbitrary linker argument, so
every other foreign symbol must resolve from the selected driver's ordinary closed environment or
the build fails. Windows File symbols are target-bound and resolve to an independent inline-handle
C component only for `x86_64-windows-msvc`. ADR 0264 exposes the same closed symbol set through the
compiler-bundled public `std::fs` module without opening linker inputs. `experimental run`
never binds host symbols and reports the interpreter capability boundary.

## Stable workspace check v1

`fairyc check [--locked]` is the stable current-workspace verification command. It accepts no
positional sources and loads the strict `fairy.toml` closure under the process source root. Ordinary
mode creates or refreshes canonical `fairy.lock`. Plain `--locked` requires an exact existing lock
and writes nothing. The loader selects the bundled SDK for actual `std::*` imports. The compiler checks
the package closure and produces verified MIR without requiring an entry point, backend, toolchain,
network, or child process.

Go Stage 0 also accepts `fairyc check --locked --cache` on supported native hosts. It verifies the
same lock and checks the current sources before reusing verified MIR under
`build/fairyc-check-cache-v1`. Each cache format keeps up to 256 records and 64 MiB. You can delete
the cache directory between checks. Unavailable, stale, or invalid entries fall back to normal
checking with the same output and exit codes. `--cache` requires `--locked`.
The Go CLI also shares these cache entries with locked executable builds.

Text-mode success is exactly `check ok: <instances> instance(s), <sources> source file(s), <functions>
MIR function(s), lock <updated|unchanged|verified>`. The command freezes codes 0, 2, 3, 4, and 7 for
success, invalid invocation, source diagnostics, internal/output failure, and package/manifest/lock
failure.

In the Go CLI, `fairyc check --json [--locked [--cache]]` returns one newline-terminated
`fairyc.check-report/v1` object on stdout for those outcomes with exit codes 0, 3 and 7.
The report has `schemaVersion`, `status` (`ok` or `failed`), `lock`, `summary`, and
`diagnostics`. `lock` is `updated`, `unchanged`, or `verified` when lock processing
completed, and null otherwise. Successful reports contain a summary with `instances`,
`sourceFiles`, and `mirFunctions`, and an empty diagnostics array. Failed reports have
a null summary.

Each diagnostic has a `code` and a `location`. The compiler uses its existing source
codes, `unsupported-source` for unsupported constructs, and `lock-failure` or
`workspace-failure` for package-category errors. Locations contain a canonical
workspace-relative `path` with slash separators and zero-based, half-open source byte
offsets `startByte` and `endByte`. A missing local source location is null. The optional
`related` array contains `role` and `location` for related spans in compiler order.
Reports omit human diagnostic text and source excerpts. Usage and internal failures keep the
text diagnostic on stderr. JSON mode preserves lock and cache behavior, and cache hits and
fallback use the same report.

The authored Windows and Linux candidate dispatchers also accept
`check --json [--locked]` for local comparison with the Go CLI. This preview covers
success, workspace and lock failures, a single missing-semicolon diagnostic, and
return-type mismatches with their declared result type span. It uses the same
report fields, byte offsets, and exit codes in those cases. The candidate reports
an uncovered diagnostic on stderr with exit 4 and an empty stdout. Use the Go CLI
for full diagnostic sets, retained SDK selection, or JSON checks with `--cache`.

## Stable C static library build

`fairyc build-lib --output build/library.zip --export module::function=fairy_symbol`
builds the [C static library ABI v1](../abi/c-abi-v0.md#c-static-library-abi-v1)
in the Go CLI. Repeat `--export` to select other functions from the root package.
The command uses the same native host, toolchain, profiles, and lock policy as
`build`. Use `--release` for optimization and `--locked` to verify the existing
lock without writing it. A workspace can build a library without a Fairy `main`.

Add `--abi-records` to export flat, nonempty `@repr(C)` records of fixed-width
integer fields by value. The header declares each public C record and checks
its size, alignment and offsets. Scalar-only exports keep the same header
with or without the flag. See the [record library example](../../examples/c_record_library/README.md).

Add `--abi-nested-records` to select ABI v2 and allow those records to
contain other `@repr(C)` records by value, up to eight record levels.
The ABI v2 header defines transitive field types before their parent
records. See [nested record exports](../abi/c-abi-v0.md#opt-in-nested-record-exports-abi-v2).

Add `--abi-byte-arrays` to select ABI v3 and allow fixed `u8[N]` members in
those records, including nested records. See
[byte array record exports](../abi/c-abi-v0.md#opt-in-byte-array-record-exports-abi-v3).

Add `--abi-integer-arrays` to select ABI v4 and allow fixed `u16[N]` and
`i32[N]` members alongside the ABI v3 types. See
[fixed integer array record exports](../abi/c-abi-v0.md#opt-in-fixed-integer-array-record-exports-abi-v4).

The portable output must end in `.zip` under `build/`. On either supported host,
the ZIP contains `fairyc_exports.h` and the host archive
(`libfairyc_exports.a` for Linux or `fairyc_exports.lib` for Windows).
Add `--cmake` to include a relocatable CMake import for `FairyC::Exports` and
a JSON manifest with the target, ABI and exported symbols.
See the [CMake consumer bundle](../abi/c-abi-v0.md#cmake-consumer-bundle).
With `--cmake --bundle-name <name>`, use `FairyC_<name>::Exports`. The name
also qualifies the bundle filenames and public record tags. Exported C
symbols still come from `--export`.
Add `--cxx23` to make the generated C header usable from C++23. With
`--cmake`, the imported target also works in C++-only projects. The option
retains the selected C ABI and rejects incompatible public record identifiers
before publication. See [C++23 consumers](../abi/c-abi-v0.md#c23-consumers).
Add `--abi-report` to include the public C interface as a separate JSON member.
The option works with and without CMake metadata.
Add `--verify-bundle` to include the report, verify the C header and archive
against it and the export list, and record the three member hashes in a
[verification receipt](../abi/c-abi-v0.md#verified-c-bundle).
Verification failures use the native build failure code before publication.
Publication creates one complete ZIP and refuses to overwrite an existing path.
Success is `built library: <path> (<target>, lock <state>)`. Invalid invocation,
source, transport, native build/publication and package failures use codes
2, 3, 4, 6 and 7 respectively.

## Linux AMD64 C shared library preview

`fairyc build-lib --shared --output build/shared.zip --export module::function=fairy_symbol`
builds a C11 shared library from the root package on Linux AMD64. The preview
supports the ABI v1 scalar boundary and flat integer records with
`--abi-records`. Use `--locked` to verify the workspace lock and `--release`
for optimization. The ZIP includes a header, ELF `.so`, ABI report and shared
verification receipt. `--bundle-name <name>` qualifies the header, library,
SONAME and public record tags. Add `--cmake` to include an imported shared
target and JSON metadata. The six-member bundle uses a v2 shared receipt
that also binds the two CMake files. The four-member format keeps v1. See the
[shared library guide](../abi/linux-amd64-shared-preview.md).

The preview validates its ELF image and the exported symbols before
publishing one complete ZIP at a new path. Bad options and unsupported hosts
exit 2. Native compile, link, verification and publication failures exit 6.
Success is `built shared library: <path> (x86_64-linux-gnu, lock <state>)`.
The static path remains the default and retains its options and output.

## Stable C library bundle verification

`fairyc verify-library <bundle.zip> [--expected-sha256 <hex>]` verifies a
ZIP produced by `build-lib --verify-bundle` or `build-lib --shared`. It reads a regular local file
of up to 128 MiB and needs no workspace, compiler, extraction or network.
It checks the receipt and its member hashes, compares the ABI report, and
inspects the object target and `fairy_` symbols in the static archive or
the loader metadata and dynamic exports in the shared library.
For CMake bundles it also checks the optional member names and the JSON
metadata against the interface. For shared CMake bundles the verifier
reconstructs both CMake members from the verified ELF and ABI report and
requires exact bytes. It never evaluates the CMake script.
See [verified C bundles](../abi/c-abi-v0.md#verified-c-bundle).

The optional expected SHA-256 is 64 hexadecimal digits from a separate
trusted source and binds the entire ZIP. On success the command prints the
target, ABI, export count and ZIP SHA-256 and exits 0. An invalid or
unreadable bundle exits 1 with a diagnostic and empty stdout, bad invocation
exits 2, and a failed write of the result exits 4.

## Stable C library interface comparison

`fairyc abi-diff <baseline.json> <candidate.json>` reads two extracted
[C library interface reports](../abi/c-abi-v0.md#public-c-interface-report)
for the same target. It does not need a Fairy workspace or native toolchain.
Arguments may be absolute paths or relative to the invoking directory.
Each report is a regular file of at most 4 MiB.
The command prints changes in stable order and exits 0 for identical
interfaces or additions only, 1 for incompatible changes, 2 for invalid
reports or arguments, and 4 when writing the result fails.

## Stable workspace build v1

`fairyc build [--release | --debug] [--locked [--cache] [--verify-native] [--json]] [--timings]` is the stable native build for the current workspace.
The Go CLI takes `--cache`, `--verify-native` and `--json` only with `--locked`.

On Linux AMD64 the Go CLI accepts `build --debug` for development builds.
It rejects `--release` together with `--debug` and rejects `run --debug`.
The executable contains DWARF line information for mapped local Fairy
functions and statements. Run GDB from the workspace root with the same
sources used for the build. See the
[Packet Ledger walkthrough](../../examples/packet_ledger/README.md#debug-a-checksum-mismatch).

Debug builds can reuse checked MIR with `--locked --cache` and bypass
the generated native object cache. They keep the development profile,
output path and receipt format. The executable can be larger and include
source paths. Unmapped operations, runtime code and adapters may show
generated C locations. Function and variable names use C backend symbols.

The Go CLI also accepts `--timings` with either profile and lock mode. A
successful build writes one `fairyc.native-build-timings/v1` JSON line to
stderr. The regular text or `--json` result on stdout retains its format.
The report describes the host target, compiler and profile, command elapsed
nanoseconds through publication, and tool-call counts and summed nanoseconds
by stage. `compile/link` identifies a combined tool invocation. Sums can
overlap when tools run in parallel and include unsuccessful calls and retries.
Object counts describe lookup outcomes per cache lane, including `hit`,
`no_record` (no readable key record), `invalid_object`, `link_rejected` and
bypasses such as `ineligible`, `store_unavailable`, `input_unavailable` and
`snapshot_unavailable`. A Linux partition can probe the `partition_snapshot`
lane before using the full `partition` lane. An outcome is not a savings estimate.

The optional `build` object reports wall times in `workspace_ns` (loading,
parsing and lock handling), `verification_ns` (reuse checks), `frontend_ns`
(checking and lowering) and `emission_ns` (C emission and toolchain selection).
The `identity` step measures a group of compiler and subtool identity probes
that may overlap native work on misses. `build.artifact` reports `hit`,
`no_record`, `output_changed`, `native_changed`, `compiler_changed`,
`lock_updated`, `invalid_object` or a bypass such as `ineligible`,
`toolchain_bypass`, `identity_unavailable` or `store_unavailable`.
On a hit the native step and object maps are empty.
When `--locked --cache` reaches the frontend, `build.mir_policy` reports
`persistent` or `direct_small_workspace`. This describes the chosen check
policy, not the number of verified cache hits.

If preparation, the native build, or publication fails, `--timings` appends
one JSON line with the same schema after the regular stderr diagnostics. It
records the elapsed time through failure and the tool and cache observations
collected so far. On failure only, the `failure` object has a `stage` and a
`reason`. The stage identifies the failing native step when available, such
as `compile`, `link` or `compile/link`. Otherwise it is `prepare`, `native`
or `publish`. The reason is `timeout`, `canceled` or `error`. The target is
empty before host target resolution, and the compiler is empty until the
native build produces an artifact. Stdout and the exit code retain the
ordinary failure behavior. Invalid arguments produce the invocation
diagnostic without a timings report.

The Go CLI also accepts `--compile-timeout-seconds <1..600>` and
`--link-timeout-seconds <1..600>` on `build`, `run` and `package`.
Each accepts one canonical decimal argument. On `run`, place build flags before
the `--` program argument separator.
The command accepts no positional source, output path, target, compiler, linker, profile value,
cache path, configuration flags, network, or stdin input. The validated root package name selects
`build/<package-name>.exe` on Windows or `build/<package-name>` on Linux. Default mode uses the low-optimization development profile;
`--release` selects the ordinary optimized profile without LTO.

The command applies the stable check lock policy, requires root `main::main` with type
`fn() -> i32`, and reuses the closed package-aware `x86_64-windows-msvc` C11, project-owned support,
MSVC, PE, and unwind pipeline on Windows. Linux GNU amd64 with glibc uses the existing Linux C11 transport and GCC (preferred) or Clang from PATH. The complete new image is linked and inspected before a synced
staging file replaces the previous default artifact. Failures before successful replacement retain
the previous artifact and remove staging state.

[ADR 0564](../adr/0564-native-build-deadlines.md) defines the native time limits.
When both flags are omitted, Linux partitions share a 60-second build deadline
and the other host tool invocations retain their 60-second deadlines. When
either flag is supplied, Linux uses separate compile and link phase budgets
and Windows uses per-tool budgets. An unspecified phase uses 60 seconds.
Resource compilation uses the compile limit. The limits exclude frontend
checking, toolchain discovery and program execution.

On Linux AMD64, `--release` single-unit builds with system GCC can reuse the
generated object for inputs of at least 128 KiB with either time limit set.
The compile budget covers the snapshot and missing object work. The runtime
is compiled in this path, and each build links with its own link budget.

Ctrl+C during native compilation or linking cancels active tools and waits for cleanup. An
interrupted native build reports exit 6 without a success payload. Diagnostics
identify the phase and the generated or declared unit when applicable. A
combined driver invocation reports `compile/link`. An artifact already
published before cancellation is retained and reported as such.

On Windows, the optional workspace-root `fairy.windows.json` adds the prototype
native application inputs defined by [ADR 0552](../adr/0552-minimal-windows-gui-build.md):
an explicit console/GUI subsystem, bare SDK libraries, C bridge files, `.rc`
resources and explicit Fairy functions used by the same C build. GUI startup
retains Fairy `main()` through CRT `mainCRTStartup`.
`build` and `run` read these native inputs freshly, separately from source locks
and frontend caches. Missing config retains the existing console path; native
tests and compiler-host bootstrap do not acquire GUI settings implicitly.
Native C and resource includes are trusted tool inputs. These inputs introduce
no raw linker flags or public Fairy callback export contract.

On Linux, [ADR 0562](../adr/0562-linux-native-application-c-inputs.md) defines
the optional `fairy.linux.json` for declared project C sources and same-build
Fairy bindings. The Go CLI resolves these inputs only in native workspace
builds and runs. On Linux AMD64 an optional [library list](../adr/0576-linux-library-linkage.md)
such as `"libraries": ["sqlite3", "m"]` adds ordered host libraries after
the objects. Supply at most 16 unique names matching `^[a-z][a-z0-9_]{0,63}$`.
The manifest still requires one to 16 C sources. The existing build receipt
covers the manifest bytes. System library files remain outside the source
lock and local verification. These builds link on every invocation.

Default success output is `built: <path> (<x86_64-windows-msvc|x86_64-linux-gnu>, <development|release>, lock
<updated|unchanged|verified>)`. The command freezes codes 0, 2, 3, 4, 6, and 7. This command
stability does not promote the target's independent `emittable`, `conformant`, or `supported`
status. Native compilation uses the bounded private runtime-object cache
described in [ADR 0428](../adr/0428-native-runtime-object-reuse.md) and, for Windows release builds, the separate
two-entry generated-unit cache in [ADR 0486](../adr/0486-bounded-windows-generated-unit-reuse.md).
`build --locked --cache` verifies the lock and on a final artifact miss can reuse
verified package MIR from `build/fairyc-check-cache-v1`, the same bounded cache as
`check --locked --cache`. A missing or unusable entry uses normal compilation. The option can
populate the cache and preserves the lock, output format, exit codes and artifact publication
rules. An eligible Linux development build with a single local package
of at most 128 KiB and no existing check cache can check directly without
creating a persistent MIR cache. An existing check cache remains eligible.

For eligible Linux AMD64 GCC development builds, both plain and
locked builds can [reuse the published executable](../adr/0574-linux-final-build-reuse.md)
after workspace and lock validation. The same applies to [locked GCC release builds](../adr/0587-incremental-build-and-editor-reuse.md) on this target. This includes [generated partitions](../adr/0575-incremental-development-partitions.md)
with verified common header, runtime and link inputs. On edits, unaffected
objects can be reused while the executable is linked again.
A final executable hit skips semantic compilation,
C emission, native commands and publication. Remove the executable to force
a rebuild. On a miss the regular compilation path applies. The OS user cache is separate from workspace outputs and may be written with
`--locked`. Failure of native object caching falls back to ordinary object compilation.
On Windows, release applications with private Fairy bindings can also reuse large
generated partition objects through a separate bounded user cache. Generated
inputs are preprocessed for each build. Bridge sources and resources follow
the regular build path, and each build links and inspects the resulting image.

`build --locked --verify-native` checks the current host's native application
with the additional files listed in `fairy.native-inputs.json`. It verifies
GCC/Clang or MSVC dependency reports against staged headers and compiles
supported Windows resource scripts with staged assets. Generated object reuse
is bypassed for this mode so each compile provides its dependency report.
The existing output text and exit codes apply.
[Local native input scope](../package/local-registry-preparation-v1.md#verify-project-local-headers-and-resources)

`fairyc build --locked --json` prints one
`fairyc.workspace-build-receipt/v1` JSON object after the executable has
been published. The receipt identifies the relative artifact path, its
SHA-256, target, profile, C toolchain and exact verified `fairy.lock`
SHA-256. `sdk` describes the locked standard library when present and is
`null` for projects that do not depend on it. The receipt sorts the
active host's native input paths and records their SHA-256 values. The
`declared` scope records configuration, C and RC inputs. Combining
`--json` with `--verify-native` uses the `verified-local` scope and
includes the input list, staged headers and resource assets.
The hashes identify the selected inputs and the published artifact bytes.
Build and publication failures print no receipt and keep their usual
diagnostics and exit codes. The default text and `check --json` contract
remain available.
[Build receipt schema](../../spec/cli/stable-workspace-build-receipt-v1.schema.json)

## Stable workspace run v4

`fairyc run [--release] [--locked] [-- <program-args...>]` compiles and executes the current
workspace through the same manifest, lock, root `main::main`, development/release profile, and
closed host pipeline as stable build. The Windows PE/unwind or Linux ELF image is inspected before
execution, exists only in compiler-owned temporary storage, and is removed afterward. It does not
create, replace, read, or execute the retained build artifact. Linux runs in the invoking workspace and receives process arguments through `main(int argc, char **argv)` when the public process APIs are used.

The command accepts no positional source, output, target, compiler, linker, profile value, cache,
JSON, configuration, or network input. The first `--` separates compiler options from program
arguments: every argument after it becomes the temporary program's process argument in order, the
delimiter itself is excluded, and `build` and other stable commands still reject the delimiter.
`run -- --locked` passes `--locked` to the program, while `run --locked -- x` keeps the compiler
option and passes `x`; an unknown flag before the delimiter is the existing invocation error, and a
NUL byte in any program argument is rejected before compilation. On Windows, the generated C entry remains
`int main(void)`; the program reads its arguments through the effect-free `std::process` surface
against the UCRT wide argv, which the stdlib adapter materializes once with
`_configure_wide_argv(_crt_argv_unexpanded_arguments)` before strict UTF-8 conversion. After
compilation, linking, and PE/unwind inspection succeed, the caller's stdin is attached directly to
the temporary program without
compiler-side pre-reading, decoding, retention, logging, replay, or a separate byte ceiling.
Pre-launch failures consume no program input. Bounded program stdout and stderr are forwarded to
their matching compiler streams without a success banner. Capture uses separate OS pipes under one
shared 64 KiB ceiling, so stream identity is preserved but cross-stream order is unspecified.
Input liveness remains bounded by the existing process timeout.

A normal return becomes the `fairyc` process status (full `i32` on Windows, low eight bits on Linux). After launch, a
status numerically equal to 2, 3, 4, 5, 6, or 7 is still program-owned. A compiler-private run-only
trap-control pipe distinguishes reserved trap statuses from equal normal results: every program
stderr byte is forwarded, `trap: <category>\n` is appended, and the command returns 5. When the
private receipt identifies a source in the compiled snapshot with a valid UTF-8 byte
range, a second line follows: `  at <workspace-path>:<line>:<column>\n`. Lines and Unicode scalar
columns are one-based; tabs count as one column. Local paths include the manifest's source directory;
SDK paths use the `@sdk/stdlib/` prefix. CR, LF, and tab in display paths use diagnostic path quoting.
Workspace run receipts qualify source names with build-local package IDs, so identical file names
in different packages or feature instances resolve separately. These receipt keys are compiler-private;
the displayed paths remain workspace-relative. Missing or invalid locations keep the category-only
form. Positions use the compiled source bytes without rereading files after execution. Experimental
`run-workspace` uses the same trap text. The control channel is not public runtime ABI,
authentication, or hostile-code isolation.
Pre-execution invocation, source, internal/output, build/execution, and package failures retain codes
2, 3, 4, 6, and 7 respectively without promoting target maturity. The same private
native-object cache policy as stable build applies.
An input transport failure after launch is an execution failure and cannot roll back program effects.
The embedding helper `cli.Run` still supplies EOF; callers use `cli.RunWithInput` to provide a stream.

Ordinary mode may update `fairy.lock` after a valid graph is loaded even when later compilation,
execution, a nonzero program status, or a program trap follows. `--locked` performs no write. A
compiler-output write failure after program execution returns code 4 but cannot undo earlier bytes
or program effects; no executable is retained.

## Stable workspace test v15

`fairyc test [--json] [--locations] [--native [--release] [--stdin | --stdin-file <portable-workspace-file>] [--timeout-seconds <1..60>] [--jobs <1..2>] [--capture-output] [-- <program-args>...]] [--workspace | --package <package-uid>] [--dir <portable-test-directory>]... [--file <portable-test-path>]... [--exact <test-identity>]... [--locked]` first loads and locks the ordinary production workspace, then overlays only
the root package's optional exact-lowercase `tests/` tree in memory. `--package` instead selects one
exact local manifest package UID that has exactly one root-reachable resolved instance and overlays
only that package's tree. Unknown, unreachable, SDK, or feature-instance-ambiguous selections are
code-2 invocation failures with no report. `--workspace` is mutually exclusive with `--package` and
overlays every local package that contributes exactly one instance to the root-reachable production
graph. It excludes SDK and catalog-only unreachable packages and rejects an ambiguous feature
instance before a report. Ordinary check, build, run,
emit, lock, interface, and cache inputs never include those files. The tree may not be a symlink or
overlap the selected package's production source; the default root tree also may not overlap an
explicit workspace member path. It shares the workspace source budgets and maps
`tests/path.fy` to `module tests::path;`. An absent or empty tree is valid.

Argument-free `@test` selects exactly private safe zero-argument free functions returning `void`;
invalid placements or shapes are `E9001`. Other functions in test modules are ordinary private
helpers. After removing only validated harness markers from the in-memory AST, the command runs the
package-aware semantic, Flow, MIR lowering, and verifier pipeline. Default and `--package` execution
runs each test by canonical `<module>::<function>` order. Workspace mode uses the globally ordered
`<package-uid>::<module>::<function>` identity. Each semantic test receives a fresh deterministic
interpreter state. `--native`
instead clones the verified MIR per test, appends and verifies one private i32 harness that calls
the selected void entry, emits only its reachable host closure, compiles and inspects a temporary
PE on Windows or ELF on Linux, and runs it in a fresh process and temporary directory. Native stdin is EOF by default. Explicit
`--stdin` requires exactly one selected test after complete compiler admission, then attaches caller
input directly only after compilation, linking, and host image inspection. It does not pre-read,
buffer, replay, retain, decode, or impose a separate byte limit. Zero or multiple selected tests fail
as code 2 without consuming input or launching a process. Without a delimiter the program argument
list is empty; native values after the first `--` are forwarded unchanged.
Development uses the low host profile; `--native --release` uses its optimized profile. A trap fails that test and later
tests continue. Interpreter or backend capability rejection aborts as code 2 rather than becoming a
false test failure.

Repeatable `--exact` values select the active mode's canonical identities byte-for-byte. Default and
`--package` use `<module>::<function>`; `--workspace` requires the package-qualified form. The
selector order does not affect canonical execution/report order. Duplicate selectors, missing
values, and identities absent from the complete discovered set are code-2 invocation errors with no
report. Selection happens after test declaration validation and limits execution only: syntax,
semantic, Flow, MIR, and verifier admission still cover the complete test overlay.

Repeatable `--file` values select admitted test sources byte-for-byte in the same portable
workspace-relative path domain emitted by `--locations`. Root paths retain `tests/`; member paths
also retain their workspace prefix. Matching is case-sensitive and accepts only `/`, with no host
normalization, glob, directory, or fuzzy form. Distinct values form a union; missing, duplicate, or
unknown values are code-2 invocation errors. A known admitted file with zero tests succeeds with the
existing zero-test report. `--file` does not combine with `--exact`, and selection still occurs only
after complete-overlay test declaration and compiler admission.

Repeatable `--dir` values recursively select descendants of exact portable test-source directories.
The directory catalog is derived only from admitted file paths and includes each file's parent plus
its ancestors down to that package's `tests` root. It never reopens a user-supplied path and never
admits ancestors above `tests`. Root directories look like `tests/unit`; member directories retain
their workspace prefix, such as `libs/answer/tests/unit`. Matching is byte-for-byte, case-sensitive,
and `/`-only. A backslash, absolute spelling, dot segment, trailing slash, duplicate, missing value,
or directory absent from the admitted catalog is a code-2 invocation error. An empty filesystem
directory is not cataloged; a directory backed by admitted files with zero `@test` declarations is
valid and produces the existing zero-test report. Distinct directory selectors form a recursive
union. `--dir` does not combine with `--file` or `--exact`, and selection still occurs only after
complete-overlay test declaration and compiler admission. Text and v1/v2/v3 JSON report bytes remain
unchanged.

`fairyc test --list [--json] [--locations] [--workspace | --package <package-uid>] [--dir <portable-test-directory>]... [--file <portable-test-path>]... [--locked]` is a separate discovery mode and does not combine with `--native`,
`--release`, `--stdin`, `--capture-output`, or `--exact`. It retains the complete overlay's syntax, declaration, semantic, Flow,
MIR, and verifier admission, then emits `test <identity>` in canonical order without invoking the
interpreter, backend, MSVC, PE inspector, or a test process. Its final line is
`test list: <count> discovered; lock <updated|unchanged|verified>`. Zero tests emit only that line.
With `--json`, stdout is one compact newline-terminated object containing `schemaVersion`, the
canonical `tests` string array, matching `count`, and `lock`. Default and `--package` use
`fairyc.test-list/v1`; `--workspace` uses `fairyc.test-list/v2` for the qualified identity domain.
The field set and text form are otherwise unchanged. Duplicate `--json` is an invocation error.
Listing succeeds with code 0, shares source/package/internal/output failure classifications, and
cannot produce execution trap code 5 or native build code 6.

Without `--json`, completed lines are `test <identity> ... ok` or
`test <identity> ... FAILED (<trap-category>)`. The final line is
`test result: <ok|FAILED>. <passed> passed; <failed> failed; lock <updated|unchanged|verified>`.
Zero tests succeed with only the final line. Codes are 0 for all
passing, 2 for invocation/capability/default native-program-output rejection, 3 for source or declaration
diagnostics, 4 for internal/output failure, 5 for one or more trapped tests, 6 for native
toolchain/build/inspection/execution failure, and 7 for workspace/test-source/lock failure. Default
mode invokes no target backend, toolchain, process, network, or host I/O. Native mode requires local
Windows x64 MSVC or Linux GNU amd64/glibc with GCC or Clang, performs no network access and retains no artifact. A report writer may accept a
prefix before code 4; ordinary lock maintenance and earlier native test effects may precede later
failure, while `--locked` writes nothing.

Only native execution accepts `--stdin` and the first `--` as a compiler/program delimiter. Semantic
execution and `--list` reject `--stdin`. Before the delimiter it opts one selected native process
into direct caller input; after the delimiter it is an ordinary program argument. Every following value
is forwarded unchanged to each selected isolated test process; the delimiter itself is excluded.
Flag-looking, empty, and non-ASCII UTF-8 arguments are preserved, while an embedded NUL is a code-2
invocation failure before workspace loading. Semantic execution and `--list` reject the delimiter.
Arguments and stdin are process input and do not alter text reports or stable JSON schemas.

Explicit `--stdin-file <portable-workspace-file>` is native execution input and does not combine
with `--stdin` or listing. The path is canonical `/`-separated, workspace-relative, and opened
through a containment-enforcing root after complete compiler admission. It must identify a regular
file of at most 65,536 bytes. The final component cannot be a symlink and uses the same
regular-file identity and nonblocking Linux admission as explicit source input. The compiler reads
it once, then gives every selected isolated test a fresh reader at byte zero; empty files replay EOF.
Missing, non-regular, oversized, unreadable, or
escaping files fail as code 7 with no process launch. Reports and schemas are unchanged.

Explicit `--timeout-seconds <1..60>` is canonical decimal and native execution only. It bounds each
test process after compilation, linking, and PE inspection; omission preserves 60 seconds. Timeout
is code 6 execution-infrastructure failure, emits no completed report, stops later execution, and
retains no artifact. It does not change compiler/toolchain timeouts or report schemas.

Explicit `--jobs <1..2>` or `--jobs=<1..2>` is accepted only with native execution.
The default is 1. With 2, C generation stays sequential and up to two C builds may overlap.
Test processes, diagnostics, and the report are handled in the selected test order.
On an infrastructure or capability failure, later test processes are not launched.
The command waits for any started C builds to finish and remove their temporary files.
The option leaves report bytes and exit-code rules unchanged.

Explicit `--capture-output` is accepted only with native JSON execution. Before the delimiter it
selects `fairyc.test-report/v4`; after the delimiter it is an ordinary program argument. Every v4
outcome requires canonical padded base64 `stdoutBase64` and `stderrBase64` strings, including empty
strings for empty streams. Exact process bytes are encoded without UTF-8 decoding. A recognized trap
uses the separate private control pipe, so stderr is encoded unchanged.
`source` remains opt-in through `--locations`. The existing shared 64 KiB capture ceiling remains
fail-closed and the report does not claim cross-stream ordering. Without the flag, native output
remains a code-2 capability rejection and all text plus v1-v3 JSON bytes remain unchanged.

Execution-mode `--json` without output capture replaces only the complete report bytes with one compact newline-terminated
object. Default and `--package` use `fairyc.test-report/v1`; `--workspace` uses
`fairyc.test-report/v2` for qualified identities. Both preserve canonical outcome order and process codes while adding
the exact engine, nullable target/profile, per-test passed/failed outcome and nullable trap category,
matching count/passed/failed totals, aggregate status, and lock state. Interpreter reports use null
target/profile; native reports identify `x86_64-windows-msvc` or `x86_64-linux-gnu` and `development` or `release`.
Compilation, capability, toolchain, inspection, execution-infrastructure, and package failures emit
no JSON report. Timings, host inventory, toolchain versions, program streams in v1-v3, and temporary
harness or artifact identities are absent. V4 adds only the two base64 stream fields defined above.
Text execution output remains byte-for-byte unchanged when both
`--json` and `--locations` are omitted.

`--locations` is an additive explicit source-anchor mode for listing and execution. It does not
change discovery, canonical test identities, `--file`, `--exact`, ordering, compilation, execution, exit
codes, or locking. Text test lines insert
` at <portable-workspace-relative-path>:<one-based-line>:<one-based-byte-column>` immediately after
the identity. JSON uses `fairyc.test-list/v3` or `fairyc.test-report/v3` in root, selected-package,
and workspace modes. Located list reports retain the canonical `tests` array and add an equally
ordered `locations` array. Located execution outcomes add `source`. Every source record contains
the owning manifest package UID, portable workspace-relative test path, function-name line and byte
column, exact half-open name byte span, and the validated source's `fairyc.source-file/v1` plus
`fairyc.source-line-map/v1` identities. The command derives all fields from the already-contained
validated bytes; it does not reopen a path or emit absolute paths, source text, timestamps, or host
separators. Consumers must match both identities before treating a retained span as current.

## Stage 0 surface

| Command | Purpose | Code generation |
| --- | --- | --- |
| `fairyc new <package-name> --uid <package-uid>` | Create one exact no-overwrite starter project below the current directory | Fairy C source only |
| `fairyc check [--locked]` | Check the current manifest-owned workspace through verified MIR | No |
| `fairyc check --json [--locked [--cache]]` | Return a versioned workspace check report with byte spans | No |
| `fairyc build [--release] [--locked [--cache] [--verify-native] [--json]]` | Build or replace the current root package's one host executable | Yes |
| `fairyc build-lib --output <build/library.zip> --export <module::function=C_symbol> [--release] [--locked] [--abi-records] [--abi-nested-records] [--abi-byte-arrays] [--abi-integer-arrays] [--cxx23] [--cmake [--bundle-name <name>]] [--abi-report] [--verify-bundle]` | Build a header and host archive ZIP from explicit root-package functions | Yes |
| `fairyc abi-diff <baseline.json> <candidate.json>` | Compare public C library interfaces for the same target | Yes |
| `fairyc verify-library <bundle.zip> [--expected-sha256 <hex>]` | Verify a received C library bundle offline | Yes |
| `fairyc fetch --locked --offline [--dry-run] [--json]` | Preview or restore locked workspace package sources from the local cache | Yes |
| `fairyc run [--release] [--locked] [-- <program-args...>]` | Build and run the current workspace as one temporary host image, forwarding arguments after `--` to the program | Yes |
| `fairyc test [--json] [--locations] [--native [--release] [--stdin | --stdin-file <portable-workspace-file>] [--timeout-seconds <1..60>] [--jobs <1..2>] [--capture-output] [-- <program-args>...]] [--workspace | --package <package-uid>] [--dir <portable-test-directory>]... [--file <portable-test-path>]... [--exact <test-identity>]... [--locked]` | Run all, exact portable test directories, exact portable test files, or exact canonical root, selected-package, or root-reachable workspace `@test fn void` entries through the semantic interpreter or one temporary host image per selected test, with human or stable JSON output, optional exact-current source anchors, native process arguments after `--`, direct caller stdin for exactly one selected native test or bounded stdin-file replay for every selected native test, an optional bounded process timeout, and opt-in exact binary output attachments in native JSON v4 | Optional temporary native images |
| `fairyc test --list [--json] [--locations] [--workspace | --package <package-uid>] [--dir <portable-test-directory>]... [--file <portable-test-path>]... [--locked]` | Compile-admit the complete selected test overlay and list all or exact-directory/file canonical identities as text or stable JSON, optionally with exact-current source anchors, without execution | No |
| `fairyc explain ownership <file.fy>:<line> [--paths] [--json]` | Show source ownership events | No |
| `fairyc explain <diagnostic-code>` | Explain a stable diagnostic code | No |
| `fairyc targets` | Report known target profiles, status, evidence, and unavailable requirements | No |
| `fairyc doctor` | Check the current host and discover its native toolchain | No |
| `fairyc doctor --target <target-id> [--json]` | Inspect build, execution, distribution policy and local tools | No |
| `fairyc experimental doctor-target aarch64-linux-gnu` | Probe GCC and glibc for the opt-in Linux ARM64 build target | No |
| `fairyc fmt --check <file.fy>` | Check one Fairy C file against the canonical formatter | No |
| `fairyc fmt --check --workspace` | Check the local workspace sources against the canonical formatter | No |

Catalog-unreachable or feature-instance-ambiguous workspace test aggregation, fuzzy/tag/glob test filtering, parallel scheduling, cross-target native tests, target triples beyond
  the declared emit profiles and build/run's selected local host path,
additional program-input routing beyond stable run and explicit single-native-test stdin,
feature flags, and configuration precedence
remain UNDECIDED. The implemented `experimental` spellings do not settle those decisions.

### Stable single-file format check

`fairyc fmt --check <file.fy>` checks one regular, current-directory-relative
`.fy` file with the same whitespace rules as the language server. It parses
the current grammar without resolving the declared module against a source
root. This allows checks of nested modules and files outside a package
without loading `fairy.toml` or reading a lock. The command preserves the
source and writes no files. See [output and exit codes](output-and-exit-codes.md#prototype-frontend-v0).

### Stable workspace format check

`fairyc fmt --check --workspace` reads the current `fairy.toml` and its explicit
local members. It checks their declared source directories and optional
`tests/` directories in workspace-relative path order, with each file reported
once. Members pinned by `fairy.sources.json` are excluded, including before
they are restored. The check uses the same detached formatter as single-file
mode, reads no lock, resolves no dependency graph, and performs no writes.

## General requirements

- Compiler-owned prompts remain absent. Stable run may attach caller stdin to the launched program;
  the compiler does not interpret those bytes as command interaction.
- Input, output, and cache paths are resolved under documented roots and reject unsafe traversal.
- Human diagnostics go to stderr; requested artifacts and machine-readable results go to stdout or an explicit output path.
- `--json` output uses a versioned schema and contains no ANSI escapes.
- Machine-readable build and target receipts identify the applicable compiler, language, MIR, target-schema, ABI-profile, runtime, standard-library, diagnostic, package, and Atlas compatibility contracts rather than collapsing them into one compiler version.
- Deterministic commands preserve ordering across identical inputs.
- `check` must not invoke a backend or linker.
- `emit` must not silently choose a different semantic profile from `build`.
- `run` separates compiler arguments from program arguments with `--`.
- Cache inspection and cleanup are distinct from project output cleanup.
- `targets` reports `emittable`, `conformant`, and `supported` independently and cannot promote a profile while a required fixture is skipped or absent.

## Planned profile flags

The stable spelling is UNDECIDED, but the semantic profiles are fixed:

- Stage 0 development: C reference backend, low optimization, bounded reuse, and requested debug information;
- Stage 0 release: C reference backend, ordinary optimization, stripped artifact, and no default LTO;
- later development and production: backend choice is enabled only by a separate measured contract;
- release LTO: explicit ThinLTO request;
- profiling: explicit instrumentation generation and profile use;
- unsafe optimization: source-local unsafe or unchecked operations, never a project-wide silent semantic switch.

## Exit categories

Numeric codes remain UNDECIDED. The CLI must distinguish success, invalid invocation or configuration, source diagnostics, backend or linker failure, toolchain or target unavailability, and executed-program exit status.

## Review blockers

- Help, documentation, JSON schema, examples, tests, and exit behavior disagree.
- A normal development command enables expensive global optimization.
- A build option changes safe-language semantics.
- Output embeds absolute local paths without an explicit diagnostic or debug contract.
- A machine-readable result includes source contents, secrets, or unbounded compiler logs by default.

## Offline language reference

`fairyc language --json` reports the default console language, SDK version,
embedded grammar and available topics. `fairyc examples --list` enumerates
topics and `fairyc examples --topic <name>` prints one standalone program.
These commands require no project and do not modify the workspace.
