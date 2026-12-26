# Stable CLI contract v0

The v1.11 Go CLI adds [workspace diagnosis](command-contract.md#workspace-diagnosis)
and [reviewed build evidence v2](../adr/0586-reviewed-build-evidence.md).

The Go CLI adds [workspace preparation](command-contract.md#workspace-preparation) in v1.10. The lock v2 format is unchanged.

For language 21, [ADR 0577](../adr/0577-language-21-ownership-and-explicit-locks.md) takes precedence over the earlier ownership, SDK and lock rules below.


The [signed bundle v2 commands](../adr/0585-signed-package-bundles-v2.md) extend the Go CLI alongside the existing v1 export and import.

The Go CLI supports [template ownership review](command-contract.md#generic-ownership-review-go-cli-language-21) as an opt-in v2 report.

The Go CLI exposes [C header checks](../adr/0582-ffi-contract-and-header-checks.md) on Linux AMD64 GCC.

The Go build command supports [cache explanations](output-and-exit-codes.md#build-cache-explanation)
independently of the existing timing and build receipt schemas.

## Status

Accepted pre-1 command contract for the implemented stable `fairyc` surface. Experimental commands remain unstable but are owned and classified here so they cannot silently acquire stable semantics.

## Ownership and inventory

`internal/cli` owns command parsing, flags, stdin ownership, stdout/stderr separation, process status classification, workspace configuration loading, lock behavior, and stable JSON selection for the `fairyc` executable.

The exact command and flag inventory is declared in `internal/clihelp/usage.go`. The Go CLI and the bootstrap candidate help render their supported entries from that inventory. `docs/cli/command-contract.md` owns human semantics and `docs/cli/output-and-exit-codes.md` owns byte/status semantics. Experimental subcommands are inventory-visible but do not gain compatibility merely by appearing in help.

The stable top-level commands are `new`, `check`, `build`, `package`, `run`, `test`, `explain`, `targets`, and `doctor`, with source-independent `--help` and `--version` inspection. Go Stage 0 builds also expose `fmt --check`, `build-lib`, `fetch --locked --offline [--dry-run] [--json]`, `package-bundle export/import` ([ADR 0579](../adr/0579-package-reuse-and-signed-bundles.md)), `source-bundle export/import`, `sdk info --json`, and `--release-version`. The removed `emit` spelling is a stable rejection/migration surface. Every command below `experimental` is owned by `internal/cli` but remains explicitly unstable.

Flag tokenization, scalar/slice/switch multiplicity, value uniqueness and ordered
required-option checks share the internal parser in `internal/cli/flags.go`.
The shared command parsers declare accepted flags in a `flagSchema`, apply domain-value
checks in token order, and describe post-parse exclusions and dependencies as
ordered `flagRule` values. Missing-value versus duplicate precedence remains
explicit per flag, including the stable test command's value-first checks.

The parser accepts exact tokens only; it adds no aliases, equals syntax or implicit
boolean values. Stable run/test keep command-owned `--` splitting and program-input
validation. Atlas evidence retains its existing extraction-before-relation
validation through explicit token forwarding. Invocation error prefixes, help
bytes, status classification, and schema selection retain their existing contracts.

Candidate source builds made by `go run ./tools/candidatecheck native-probe` or
`go run ./tools/candidatecheck bootstrap` freeze a fresh source Go build's `--version`
report into an isolated `public_cli_data.fy` before candidate C emission. No extra
flag is required. This includes Go's module version (tags or pseudo-version and
`+dirty`), revision, modified status, SDK, language, and runtime identities. The
bootstrap seed's identity is not copied. Go is required on the build host only;
version inspection in the resulting candidate reads no workspace or Go process.
Receipts retain the report and source/oracle hashes, and built images must return
the exact report. Frontend reuse requires identical frozen version bytes, so an
older unstamped packet must be rebuilt. Both bootstrap generations use the same
generated module to preserve their image-equality comparison.

For a manually assembled source manifest, run
`go run ./tools/candidatecheck version --output .cache/<build-directory>` and
replace the manifest's authored `public_cli_data.fy` path with the returned
`generated.path`; include exactly one copy of that module. The checked-in module
is a deterministic template: a direct build that bypasses this step retains
`development` and unknown VCS fields. The narrow executable regression is
`go run ./tools/candidatecheck verify-version --candidate <seed.exe> --builder <builder.exe> --output .cache/<new-directory>`;
it compares both native profiles in the repository and an unrelated workspace.

## Exit taxonomy

The compiler failure namespace is fixed to these non-overlapping values:

| Code | Compiler meaning |
| ---: | --- |
| 0 | success |
| 1 | valid source differs from canonical formatting in `fmt --check` or `fmt --check --workspace` |
| 2 | invalid invocation, rejected selector, or explicitly unsupported command capability |
| 3 | source diagnostics |
| 4 | compiler invariant, internal processing, or output transport failure |
| 5 | recognized Fairy language trap during compiler-owned execution |
| 6 | native toolchain, target build/link, artifact inspection, or execution infrastructure failure |
| 7 | workspace, manifest, package graph, source-set, or lock failure |

`run` is the deliberate boundary: before program launch the values above are compiler statuses; after successful ordinary launch, the program's complete 32-bit status is forwarded unchanged. A recognized Fairy trap is intercepted and mapped to compiler status 5, so scripts must use the command contract rather than assume every post-launch small integer is a compiler failure.

No future compiler failure class may reuse an ordinary executed-program status by post-processing an already completed ordinary exit. New compiler classes require an explicit contract revision.

## stdout and stderr

Stable success payloads go to stdout. Invocation, source, package, toolchain, target, and internal diagnostics go to stderr unless a command's versioned report explicitly owns that outcome. Stable JSON test reports own completed language-test outcomes. `check --json` owns success, source diagnostics, and package/lock failure. Compilation or admission failures must not emit a partial success report. External writer failures can retain a prefix already accepted by the operating system and return code 4; the CLI does not claim stream rollback.

Help is deterministic, ANSI-free compiler-owned text. Stable machine reports contain no absolute host paths or source/file contents unless an explicitly versioned schema and opt-in field contract says otherwise.

For type mismatches in ordinary direct function calls, E1006 retains the expected and actual canonical types internally. Text-mode stderr shows both names quoted and module-qualified, preserving build-local package qualifiers when the names differ only by package instance. Exit code 3, the primary argument span, and the expected-type related span are unchanged. Stable JSON test modes report compilation failure on stderr without a partial stdout report. The check report uses diagnostic codes and source locations. Other mismatch sites, method and foreign calls, grammar, and SDK version are unchanged.

For ordinary direct calls, E1006 adds expected-type-declaration and actual-type-declaration related spans only when the canonical type is itself a named struct, with no fabricated declaration span for scalar, ref, or container types. Related spans retain the existing role-based ordering and expected-type parameter span; code 3, the primary span, and the JSON contract are unchanged.

## Machine-readable envelopes

Only commands that explicitly advertise `--json` or an experimental versioned JSON command may emit machine-readable success documents. Stable test reports use the existing `fairyc.test-report/v1`, `/v2`, `/v3`, and `/v4` families and stable test listing uses `fairyc.test-list/v1`, `/v2`, and `/v3`. Schema selection is driven only by the documented command mode, workspace/package scope, locations flag, and native capture mode.

Stable workspace check uses [`fairyc.check-report/v1`](command-contract.md#stable-workspace-check-v1)
only with `--json`. Its portable source locations are byte spans over the checked snapshot.
Machine reports do not change exit codes or the lock and cache policy.

Experimental JSON identities such as `fairyc.experimental.parse/v0`, target-spec, Atlas, cache, and session documents remain experimental even though their bytes are deterministic within their current schema generation. They may not be treated as a stable top-level CLI envelope.

A stable JSON generation may add no hidden source text, arbitrary file content, credential material, environment snapshot, or absolute path. Any future field that can expose user-authored bytes requires a new schema generation and explicit documentation.

## Configuration precedence

Stable workspace commands use exactly the `fairy.toml` located at the supplied process source root/current workspace root. There is no parent-directory search, environment-variable override, user config, system config, implicit profile file, network config, or prompt.

Manifest values are the configuration authority. Command-line flags only select behavior explicitly owned by that command and do not mutate manifest defaults. Ordinary workspace operation may refresh canonical `fairy.lock`; `--locked` verifies without changing that file. Go Stage 0's opt-in `check --locked --cache` may write disposable verified MIR entries under `build/fairyc-check-cache-v1`. Test source overlays are not production lock inputs.

This precedence is fixed for the stable commands. Experimental commands may require extra explicit flags but cannot alter stable configuration discovery.

## Host, runtime, and toolchain floor

`new`, `check`, semantic `test`, `explain`, and `targets` require no native compiler or linker. Their supported hosted correctness lanes are Linux amd64 and Windows amd64 under the repository's Go frontend CI. The distributed `fairyc` executable itself embeds its Go runtime; users do not need a separate Go installation to run it.

Stable `build`, `run` and `test --native` select `x86_64-windows-msvc` on Windows amd64 and `x86_64-linux-gnu` on Linux GNU amd64. Windows requires x64 MSVC and its SDK; Linux requires glibc and GCC or Clang on PATH (GCC is preferred). Unsupported hosts fail closed. Linux CLI integration and save-failure tests are in the existing Ubuntu test job. [External Drimi evidence](../compatibility/linux-drimi-20261003.md) records the tested baseline, compiler fix and remaining test expectation failure; it does not establish current-HEAD runtime-cache success.

Stable Linux command admission does not promote the target's independent conformance or distribution status. See [ADR 0425](../adr/0425-stable-linux-build-and-run.md) and [ADR 0426](../adr/0426-linux-native-workspace-tests.md).

Workspace build, run, native tests and library builds use
`stableNativeTargetOptions` to select the host target, profile and build
control. Executable and test builds share `prepareNativeProgram`. Library
builds use the C ABI emitter and their own bundle publication rules.
On Linux, cancellation reaches the static library compiler and archiver as
well as the shared library compiler and linker. A canceled tool exits through
the build failure path before ZIP publication. Native tests cancel outstanding
builds on early return and wait for cleanup. The test execution timeout
applies to the launched program.

## Linux host libraries

On Linux AMD64 with GCC and GNU ld, opt into a shared library with a
[host manifest](../../spec/cli/host-library-v1.schema.json) at the workspace
root named `fairy.host.json`. Only use trusted C inputs and a trusted
toolchain. Neither compilation nor preprocessing is sandboxed. The lock
checks reproducibility before publication. It does not authorize C code.

```json
{
  "schema": "fairyc.host-library/v1",
  "profile": "cabi",
  "sources": ["host.c"],
  "headers": ["config.h"],
  "imports": ["offset"],
  "exports": ["main::answer=fairy_answer"]
}
```

For example, declare `extern C offset(x: i32) -> i32` and write
`export answer(x: i32) -> i32 { return unsafe { offset(x) } }` in
`src/main.fy`. Put `#define DELTA 2` in `host/config.h` and include
`"config.h"` from `host/host.c`, defining `int offset(int x){return x+DELTA;}`.
The C provider is responsible for matching the declared ABI.

```sh
fairyc prepare --host-library --all --dry-run --json
fairyc prepare --host-library --all
fairyc build-lib --host-library --locked --release --output build/libdemo.so
```

The dry run compiles and links in temporary storage. It publishes neither
a lock nor a library. The development and release keys use `host-development`
and `host-release` under `x86_64-linux-gnu/` in fairy.lock. Omit `--all` to
prepare development alone, or use `--release` for release alone. Both profiles
must succeed before an all-profile update. By default, each locked build
recompiles and checks GCC, fixed arguments, manifest bytes, host files, generated source,
preprocessed translation units and linked bytes. Re-prepare after reviewing
changes. Non-reproducible C inputs such as current timestamps can invalidate
a lock. Keep separate copies of the previous lock and library for rollback.

Declare flat files under `host/` (4 MiB each, 32 MiB total). The cabi
profile admits named C imports with fixed-width integer parameters and
integer or void results. The existing export checks still apply. The
linker requires all named imports and exports and hides other definitions.
Ordinary prepare continues to check executable entry points. The opt-in
library command emits an ELF file, separate from the C ABI ZIP protocol.

The `brownie-abi5` profile selects the reviewed engine root set and fixed
versioned exports. It requires sorted imports, fc5.h and bridge.inc. See
[host staging](../../VALIDATION.md#linux-host-library-rehearsal) for the
pinned host files. A successful link does not qualify an engine for deployment.

### Review and check a C host ABI

The Linux AMD64 `cabi` profile accepts `--strict-abi` on both preparation
and locked builds. Use it consistently, including when using `--cache`.
Changing strictness changes the lock inputs. To roll back, restore the
previous lock and library or prepare again without the flag.

```sh
fairyc prepare --host-library --strict-abi --all
fairyc build-lib --host-library --strict-abi --locked --output build/libdemo.so
```

Strict preparation reserves `fairyc_imports.h` in staging. GCC includes
the reachable MIR prototypes in every declared host C unit before
compiling it. Width, signedness, arity and return conflicts fail before
linking. Use prototype-style C definitions. Each import needs a strong
function definition in the host objects. A binary or dynamic symbol alone
cannot be checked. This assumes ordinary trusted C definitions and does
not establish the types of assembler aliases or the behavior of a host
implementation. Static ZIPs and `brownie-abi5` do not use this option.

For read-only review, run the first command before editing and the
second afterwards. The parent directory must already exist.

```sh
fairyc prepare --host-library --review-abi --json >build/before.json
fairyc prepare --host-library --review-abi --json --compare-abi build/before.json
```

This mode runs Fairy verification without invoking a C compiler, updating a
lock or publishing a library. A successful review can describe effects
that are still ineligible for emission. It cannot validate C edits.
Use strict preparation for that check. Review enforces fixed-width
integer signatures (imports may also return void). Removing the last
call to a declared import reports the removal before the manifest is
updated. Publication still requires the exact reachable import set.
When an export disappears, its removed effects point to the old source.

The optional baseline is a
canonical `build/*.json` report up to 1 MiB. A completed review exits
zero even when manual review is needed. An invalid baseline or stale
`--plan-sha256 <current-plan-digest>` fails the review.

The `fairyc.host-abi/v1` report contains the target and symbol-sorted
`functions` with direction, C calling convention, Fairy parameter and
result types, byte locations and conservative effects. `evidence` records
MIR calls and cleanup sites. `host:` names declared imports. Other
external calls appear under `external:` and `unverifiedExternal`.
An unknown cost stays unknown. `abiChanges` and `effectChanges` are
independent and carry manual review reasons. Added and changed locations
refer to current sources, removed ones to the baseline. Byte offsets
are package-source-relative and end-exclusive. The current `planSha256`
covers source and host inputs and review facts, excluding the digest
itself and comparison results. A report cannot grant permissions.

### Reuse Linux host builds

Add `--cache` to `prepare --host-library` to populate the local cache
during a full build. Preparation never consumes cached objects or images.
A dry run neither reads nor writes this cache. To opt in independently
on a locked build, use the following command.

```sh
fairyc build-lib --host-library --locked --cache --output build/libdemo.so \
  --explain-build --json
```

Every unit still runs through the preprocessor. Object reuse requires
matching source and preprocessed hashes, target, profile, flags and
local GCC toolchain identity. Unsupported drivers, unknown specs or
an unavailable store fall back to ordinary builds. Use a trusted local
user cache only. The bounded `fairyc/native-host-v1` store relies on
local file metadata for tool and dependency changes.

Link reuse additionally requires all objects, the ordered lock inputs
(including the version script), GNU ld dependency and search evidence
from the original link, unchanged file signatures and a matching lock
recomputed with the image bytes. Every external dependency in the
link report needs a corresponding successful search. Partial traces
and images cached before this check require a real link. Existing
object entries and workspace locks remain usable.
Link evidence flags are observational and excluded from the logical plan.
A linker rejecting these flags can cause a second, ordinary link attempt.
Input and lock rechecks still precede publication. Omit `--cache` to
force the original full build with the same lock format.

With the option, the build report includes `cache.status` (enabled or
a bypass reason), `cache.objectsReused` (source names in build order)
and `cache.image` (hit, stored or bypass). Counters record actual calls.
Toolchain probes are outside the three stage counters.

### Explain a locked host build

Use `--explain-build --json` together to replace the output path on
stdout with one `fairyc.host-build/v1` object. To compare a later build,
save the first successful report under a different name in `build/`.
Create the directory before redirecting stdout.

```sh
mkdir -p build
fairyc build-lib --host-library --locked --release --output build/libdemo.so \
  --explain-build --json >build/first.json
fairyc build-lib --host-library --locked --release --output build/libdemo.so \
  --explain-build --json --compare-build build/first.json
```

The optional baseline must be a regular UTF-8 JSON report from a
published build, at most 1 MiB, with a canonical `build/*.json` path.
Here `published` means the requested library was written locally.
The baseline is diagnostic data only. It cannot authorize a build,
change a command or bypass verification. No report is saved automatically.

- `plan` records target, profile, release mode, ordered input names,
  kinds and SHA-256 digests, ordered compilation units and link arguments.
  The declared `imports` and public `exports` identify the symbol boundary.
  The generated exports map or definition follows the sorted input files.
- `configurationSha256` covers target, profile, release mode, ordered units
  and logical link arguments. Earlier v1 reports without these additions
  still compare using the plan. Invalid digest fields and inconsistent
  configuration digests are rejected. After a lock mismatch, review
  the changes and prepare the same mode with matching `--strict-abi`
  and `--release` flags.
- `compilerSha256` identifies the selected GCC executable file, which
  may be a wrapper. It does not identify every downstream tool.
  `preprocessed` maps source names to translation unit hashes.
  `imageSha256` identifies the linked bytes and `lockSha256` is the
  computed host lock entry. These are distinct from the full lockfile hash.
- `preprocess`, `compile` and `link` contain `calls` and cumulative
  `elapsedNs` for GCC subprocesses. Timings never affect lock or
  comparison results. The report excludes temporary root paths,
  environment variables and source contents.
- `comparison` is `unavailable` without a baseline. Otherwise it is
  `changed` or `unchanged`. The `changes` array lists observed differences
  such as `compiler`, `configuration`, `source:host.c`, `header:config.h`,
  `preprocessed:host.c`, `generated:engine.c`, `manifest:fairy.host.json`,
  `exports:exports.map`, `removed_inputs`, `image` or `lock`. Several
  differences can have a single cause. A match still recompiles and links.
- After a complete link, a mismatching lock yields `status: lock_mismatch`,
  exit 6 and a diagnostic on stderr. The requested `output` is not replaced.
  Other failures, including source lock rejection before emission, need
  not produce a report. Check the exit code before consuming the output.

`internal/cdriver` owns platform execution, trap-channel receipt validation,
output rejection and process-status normalization. Windows run stays isolated,
Linux stable run uses the workspace root, and native tests run isolated on
both platforms.

The experimental `build-workspace --target x86_64-linux-gnu` path retains its explicit `--cc gcc` or `--cc clang`, Linux amd64 glibc host, and output-under-`build/` contract. It shares the private Linux storage transport with stable build/run.

Native workspace compilation can reuse the runtime/support object in the
bounded OS user cache (`fairyc/native-runtime-v1`): 64 generations and 64 MiB
encoded bytes. Windows release builds and eligible Linux AMD64 system GCC
release builds keep two generated-unit objects within a separate 4 MiB
encoded-byte limit at `fairyc/native-unit-v1`. Linux applies the same
generated-unit cache policy with explicit compile or link timeouts.
Source checks, C emission, linking and image inspection stay fresh. Header preprocessing and compiler/profile/input identity
gate reuse; cache failures fall back to compilation. `--locked` verifies the lock
and does not disable this private cache. CLI arguments, stdout and exit codes
are unchanged. See [ADR 0428](../adr/0428-native-runtime-object-reuse.md) for
invalidation, recovery and exact runtime cache bounds,
[ADR 0486](../adr/0486-bounded-windows-generated-unit-reuse.md) for Windows unit reuse,
and [ADR 0565](../adr/0565-native-rebuild-observation.md) for Linux unit reuse.

The experimental Linux `run-workspace` path uses the same explicit toolchain and private vector linkage, executes a temporary ELF, and reports the eight-bit process status. A dedicated one-byte trap channel distinguishes a trap from an ordinary return with the same status. It retains its output rejection; stable `run` forwards program output, stdin and arguments.

## Experimental Windows host libraries

Windows AMD64 supports the same trusted `fairy.host.json` input for
`cabi` with Visual Studio 2022 17.11 or later, x64 C++ tools and the
Windows SDK. Run on Windows with the native compiler. The host selects
the target. The Linux-only `brownie-abi5` profile and `--cache` are
unavailable on Windows.

```powershell
fairyc prepare --host-library --strict-abi --all --dry-run --json
fairyc prepare --host-library --strict-abi --all
fairyc build-lib --host-library --strict-abi --locked --release --output build/offset.zip
Expand-Archive build/offset.zip -DestinationPath build/offset
```

Use a new extraction directory. The ZIP contains exactly
`fairyc_exports.dll`, `fairyc_exports.lib` and `fairyc_exports.h`.
Include the header in a C or C++ program, link against the import
library and place the DLL beside the executable. This is a host bundle
with a fixed DLL name. Keep different bundles in separate directories.
It is outside the static library ZIP verification protocol.

MSVC compiles C11 units with the static CRT, `/Od` or `/O2`, and
`/Brepro`. Strict mode forces the generated import declarations into
the host C units. A module definition file lists the public exports.
The driver checks the AMD64 objects, host function definitions and
DLL export names, ordinal mappings and local executable addresses.
Forwarded exports are rejected. The `x86_64-windows-msvc/host-development` and
`x86_64-windows-msvc/host-release` lock entries cover the build plan,
compiler, SDK selection, actual headers and link inputs, preprocessed
units and complete bundle. The optional build report's `imageSha256`
covers the ZIP. A failed build leaves the previous ZIP in place.
Regenerate after reviewing SDK or toolchain changes. Restore the
matching lock and ZIP together for rollback.

The [shared consumer fixture](../../internal/cli/testdata/host-offset)
exercises the same interface on Linux and Windows. Cross compilation
alone does not qualify a Windows build for production use.

## Compatibility rule

[ADR 0564](../adr/0564-native-build-deadlines.md) adds optional compile and link
timeouts to the Go CLI's stable build, run and package commands. It preserves
the existing success formats, exit categories and default deadlines. The
execution timeout of the launched program remains separate.

The Go CLI supports [source line debugging](../adr/0573-source-debugging.md)
with `build --debug` on Linux AMD64. The flag preserves the development
profile and existing output schemas.

On Linux AMD64 the Go CLI can [reuse a verified executable](../adr/0574-linux-final-build-reuse.md)
for unchanged GCC development builds, including eligible
[partitioned programs](../adr/0575-incremental-development-partitions.md).
[Locked GCC release builds](../adr/0587-incremental-build-and-editor-reuse.md) also qualify on this target. The workspace lock rules still apply.

The Go CLI's optional `build --timings` report uses the separately versioned
stderr format documented in the [command contract](command-contract.md).

Language /14 admits explicit scalar generic functions in stable workspace check/build/run/test
through one coordinate-bound compiler entry point. ADR 0385 owns the accepted types and remaining
generic restrictions. This changes source admission, not flags, output schemas, or exit taxonomy.

Changing a stable command's accepted flags, configuration discovery, success bytes, JSON schema selection, compiler exit classification, stdin ownership, or pre-launch/post-launch status boundary requires a deliberate contract revision with golden tests.

Adding or removing experimental commands does not by itself revise this stable contract, but help text remains the exact inventory and must change atomically with parser behavior.

## Validation ownership

`internal/cli` tests own invocation, help, stdout/stderr separation, JSON schemas, workspace failures, locks, and stable native behavior. `tools/dev/fairyc-windows-host-smoke` owns the hosted Windows native path. Repository CI runs Go vet/tests on Linux and Windows and the Windows native smoke before native CLI claims are accepted.

Stable Windows desktop `package [--locked] [--json]` and automatic configured
resource preparation during build are owned by ADR 0554. Packaging emits only
relative-path `fairyc.package-report/v1` when --json is selected. It requires
Windows amd64 with MSVC/SDK. Resource preparation and packaging use the
built-in tools with or without the desktop tooling marker.
The command performs no signing or remote publication.

## Language 21 through 24 migration preview

The Go CLI accepts `fairyc migrate --from 1 --to 4 --check --json`.
The [chain report](../../spec/cli/migration-chain-v1.schema.json) embeds
one [adjacent plan](../../spec/cli/migration-plan-v1.schema.json) per attempted
step. Register both schema IDs when validating. Generation numbers 1 through 4
correspond to language revisions 21 through 24. The same compiler checks
each step. It advances only after a ready plan, passing the exact staged
sources, manifests and regenerated lock into the next isolated workspace.
The first blocked step is last in the report. Exit 1 means all three plans
are ready with edits pending. Any rejected step retains its diagnostic exit
code. No chained write or saved-plan application is available.

Append `--trace` to this exact chain preview for the
[version 2 report](../../spec/cli/migration-chain-v2.schema.json).
Each attempted stage has a review status (`automatic` for a ready plan,
`manual` otherwise). For E7103, inspect diagnostics by code, function,
effect and path. Sites distinguish the declaration, call and implicit drop.
Lines are one-based. Use `convertedLine` for the analyzed snapshot and
`originalLine` only when mapped to local language 21 source. SDK sites
may lack an original location. Exit codes and write restrictions are
unchanged. The preview never grants an execution effect.

Each snapshot identifies the selected SDK and ordinary and generic public
interface hashes by package coordinate. An empty SDK or null hash map means
the corresponding load or check did not complete. Compare the same stage
across repetitions. Coordinates and descriptor versions may change on a
language transition. The first step's sourceLines maps each converted file
to one-based input lines indexed by converted line minus one, with zero for
blank lines. Later steps preserve source text. Lines refer to assembled
inputs if an external packager staged the workspace.

The preview compares verified signatures, loan and return origins,
foreign contracts, execution profiles, effects and cleanup paths. Language
24 records default public/private visibility. No additional effect,
authority or execution profile is inferred. Review the first reason and
make manual changes only in a separate copy.

## Language 24 execution preview

The Go CLI adds [execution contracts](../language/0031-execution-contracts.md),
`new <name> --uid <uid> --template v4` and
`migrate --from 3 --to 4 --check [--json]` or `--write`.
The [migration plan](../../spec/cli/migration-plan-v1.schema.json) accepts
the additional adjacent version pair.

For E7103 in an unannotated local export, run
`fairyc migrate --from 3 --to 4 --plan-effects --json` on the language 23 workspace.
On success it returns zero and prints a [review plan](../../spec/cli/migration-effects-v1.schema.json)
with original zero-based byte offsets, exact insertions and required execution effects.
No workspace files change. Review **every** addition to the public contract.
To accept exactly that plan, run
`fairyc migrate --from 3 --to 4 --write --accept-effects <planSha256>`.
The CLI regenerates the plan, checks the staged program and compares the digest
of the plan and all staged input/output pairs including the lock before publishing.
A stale digest, an existing effect declaration on an affected function or a
restricted entry profile violation requires fresh review. When there are no
additions, use the ordinary migration commands. Plain `--write` never grants effects.

`fairyc effects --json` checks a language 24 workspace without building
an executable. For an accepted program or execution-bound violation it
writes one [execution report](../../spec/cli/execution-v1.schema.json)
to stdout. A violation returns the source diagnostic status. Other
load or compilation failures use normal CLI errors without a report.
Use `check --json` for standard diagnostic locations including E7103.
`fairyc effects --json --trace` opts into the [execution trace](../../spec/cli/execution-v2.schema.json).
It retains the function summaries and adds the first E7103 diagnostic,
including the human-readable message, primary location and ordered
related spans from `check --json`. Success has an empty diagnostics array.
Positions are half-open UTF-8 byte offsets. An unavailable or nonlocal
source location is null. A trace never discloses an absolute SDK path.

### Experimental supervisor image

`fairyc experimental build-kernel --board <rv64-virt|x86_64-limine> [--timer-irq] [--sv39] [--irq-metrics] [--locked] [--release]`
is outside the stable CLI. It publishes `build/<board>/<package>.elf`
only after board-specific validation. Both optional flags are RV64-only.
They can be combined for the [shared vector profile](../../examples/rv64_mixed/README.md).
See [Sv39 and Limine](../adr/0612-page-ownership-and-long-mode.md).
The optional [supervisor timer](../adr/0610-rv64-timer-and-uart.md) requires a language 24 kernel.irq handler.
The additional `--irq-metrics` flag requires both RV64 options. See the
[measurement and evidence contract](../../examples/rv64_mixed/README.md#irq-measurements).

### Experimental batch source

`fairyc experimental emit-batch --target <triple> --layout <aos|soa> --export <module::function> [--simd128|--scalar] [--workers <1|2|4|8>] [--locked]`
publishes `build/batch/<triple>-<layout>.zip` with C11 source, header,
[batch plan](../../spec/cli/batch-v3.schema.json) and a Wasm-only JS
binding. This [experimental contract](../../examples/batch/README.md)
is independent of build-lib frame v1/v2 profiles and caches.
The optional [frame executor](../../examples/frame/README.md) adds a
`-wN` suffix after any scalar or SIMD suffix on Linux amd64 and Emscripten.
The batch plan and default serial API are unchanged.

### Experimental WebGPU scene

`fairyc experimental emit-webgpu [--locked]` produces
`build/webgpu/scene.bin` from language 24 main::encode. It checks the
[FGP1 command contract](../adr/0611-webgpu-sprite-submission.md) without
opening a GPU device. No stable browser build or cache profile changes.

Explicit batch modes append `-simd128` or `-scalar` before .zip.
The [strict SIMD selection rules](../language/0033-engine-math.md)
keep fallible kernels on the scalar path.
