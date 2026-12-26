# Validation

- Status: Draft

## Validation Source of Truth

This document defines the stable validation names for this repository.

## Standard Validation Names

- format
- lint
- typecheck
- test
- contract
- migration-check
- smoke
- docs
- check

## Required Final Report

Final responses must list executed validations, passed validations, skipped validations, skip reasons, and remaining risk.

## Runner Policy

Task runner files are optional. Runner `none` means no executable task runner is generated.
If a runner is generated, runner command names must match this document.
Unconfigured runner commands must fail rather than report a fake success.

## Hygiene Validation

Changes to repository hygiene files must be checked for line-ending churn, binary diff
pollution, tracked secret files, ignored build/cache artifacts, and generated-output drift.

## Scope

General validation routes must stay stack-neutral unless a runner file explicitly defines a command.

## Frontend CI dispatch

Run focused checks locally for ordinary changes. The Frontend, Measurements and Build footprint
workflows run only by manual dispatch. Pushes, pull requests and tags start no automatic checks,
and Measurements has no scheduled run.

Before publishing, dispatch Frontend once on a remote branch or tag at the exact release
revision with `mode=full` and an empty `candidate_sha`. The full route runs Go validation on
Ubuntu and Windows, Windows native smoke, 12 Windows CLI shards, four Windows candidate proof
groups, and Linux C differential. The Ubuntu Go job also tests the CI scripts. Linux C
differential requires the preceding Go and Windows jobs to pass.

With `mode=windows-preview` and an empty `candidate_sha`, Frontend only runs the released-ZIP
verification job. It uses Windows PowerShell 5.1 to download and verify the public preview.6
ZIP, require all 15 process checks, and confirm that a corrupted copy is rejected before
extraction or execution.

The Ubuntu frontend job allows 80 minutes, with a 75-minute per-package timeout
for the full native CLI corpus across both profiles. The Windows frontend job
allows 30 minutes, with a 25-minute per-package timeout.
The Windows core job runs the non-CLI packages. Twelve Windows CLI shards partition
the remaining CLI tests, examples, and fuzz seeds after applying the existing
exclusions for separate parser, lexer, and cost proofs. The shard script assigns
the longest estimated test to the least loaded shard at each step, breaking ties
by ordinal entry order and then by the lowest shard index.
`.github/scripts/windows-cli-timings.json` records top-level test, example, and
fuzz elapsed times in hundredths of a second from a completed Windows CLI matrix.
A recorded zero costs one hundredth of a second in the planner. Unmeasured entries
cost three seconds. The current Go test listing determines coverage.

To refresh the weights, save each successful Windows CLI job log in a separate
`.log` file using `gh run view RUN_ID --job JOB_ID --log`. Run
`go run ./.github/scripts/evidence timings RUN_ID LOG_DIRECTORY` and save
its output as UTF-8 in the timings file. The extractor requires one result for
each reported entry and all shards from the same matrix. Inspect the complete
assignment with `.github/scripts/test-windows-cli.ps1 -ShardCount 12 -PlanOnly`.
Use a subsequent run to compare the longest Windows CLI job and the sum of
Windows CLI job durations, both measured from job start to completion.

The four Atlas source-version parts cover disjoint fixture
sets while retaining all schema versions and both profiles. Each CLI shard allows
50 minutes, including a 45-minute package test timeout.
The Windows lexer proof allows 17 minutes for the job, including an explicit 15-minute
Go package timeout for all lexer tests. The Windows native smoke, parser groups,
and Linux C differential retain their 10-minute job limits.

`workflow_dispatch` also accepts an optional `candidate_sha`. A nonempty value overrides `mode`
and must be a full 40-character lowercase hexadecimal commit SHA other than 40 zeroes. Only
`Windows native target smoke` runs, with its 10-minute limit. The job checks the input before
checkout, checks out the requested SHA, and fails if `git rev-parse HEAD` differs from it.
This path is available only after the workflow version and target commit are on the remote
repository.

Each Windows-native attempt whose revision check succeeds writes a
`fairyc.windows-native-ci/v2` JSON receipt to the job log and step summary. It records
`sourceRevision`, `requestedRevision`, `workflowRevision`, `runId`, `runAttempt`,
`smokeOutcome`, `mixedStackOutcome` and `passed`; `passed` requires both outcomes to be `success`.
The same smoke execution writes `fairyc.windows-mixed-stack/v1` with ten low/optimized native
observations. The existing job removes stale output before the run and supplies its verified
checkout SHA. `go run ./.github/scripts/evidence windows` requires that receipt SHA, current HEAD and
`source_sha` to agree, and the requested candidate to match when specified. It validates the
complete case/profile set, source/object/image hashes, ordered live frames, handler/data/caller
addresses, callback result, C-contained catch/finally and private assertion-trap mapping.
Missing, duplicate, skipped or inconsistent evidence fails the job. Its
`fairyc.windows-mixed-stack-ci/v1` receipt retains all observations and the raw receipt SHA-256
in the job log, with revision/run identity and a compact digest summary in the step summary.
This adds no runner, native invocation, binary upload or Linux job. Configuration and local
validation do not constitute a hosted same-commit pass; that still requires an authorized push
or exact-candidate dispatch after the workflow and commit are available remotely.
The concurrency key includes the candidate SHA, so dispatches for different candidates do not
cancel each other.
An exact-candidate dispatch is not a replacement for full CI and does not establish the complete
Go and Linux validation results.

At `740fa587075c1714bee5744090096bf511bb49c5`, the first attempt of full Frontend CI
passed native smoke and the mixed-stack receipt check with all ten observations.
[Windows native smoke job](https://github.com/0disoft/fairyc/actions/runs/47341454178/job/145070086116)

On the ordinary route, Linux C differential waits for Ubuntu Go frontend and Windows native
smoke to pass and accepts the intentional skips of the Windows CLI and candidate proof suites.
On the full route it still requires all compiler jobs to pass. The `native-c` job uses
`ubuntu-24.04` and provisions the
[reference Linux toolchain](docs/abi/linux-toolchain-v0.md) with
`.github/scripts/setup_linux_toolchain.sh`. Only missing compiler, development, linker, and sanitizer
packages are installed; GCC 13 and Clang 18 are exposed through a job-local PATH directory.
Package patch versions remain unpinned. The full native fixture command still validates actual
headers, linking, startup, and sanitizers; version preflight is not a replacement for that execution.

The Ubuntu frontend job places `llvm-profdata` from the matching Clang major version
on PATH for native profile training. Install the corresponding `llvm-<major>` package
when running the full suite locally.

The Linux Go suite runs exactly once, with `go test -mod=readonly -count=1 -timeout 75m -json ./...` piped
into `go run ./.github/scripts/evidence linux`, which streams selected test output,
package summaries and failures. If a package fails with tests still running, the log names them.
The same stream supplies a log ranking of up to 20 completed tests and subtests by Go's
`Elapsed` value. Parent and subtest durations can overlap.
The validator emits `fairyc.phase2-linux-evidence/v5` and marks a
run complete only when `TestLinuxFileProgressNative`, `TestSystemHeapOOMNative`,
`TestLinuxPreparedPublication`, `TestBytesEqualExecution`, `TestBytesCompareExecution`,
`TestCheckedI64DecimalExecution`, `TestLinuxTrapReceiptProgressNative`, and
`TestPrivateVectorNestedResourceDrops`, `TestFileBufferNative`, and
`TestSDKFileBufferExecution` pass all 40 GCC/Clang
low and optimized subtests without skips, missing cases or duplicates, with any other suite failure
also rejecting completeness. The schema
version changed because the required evidence set grew from 32 to 40 cases (ten roots, four
compiler/profile cases each). The two File Buffer roots cover the native reserve/read/commit
implementation and the public SDK's binary and multi-window reads. They are consumed from the
same Go suite; no job or repeated native invocation is added. At
`740fa587075c1714bee5744090096bf511bb49c5`, the v5 receipt recorded `complete: true`,
40 passed cases and zero missing, skipped or erroneous cases.
[Ubuntu Go frontend job](https://github.com/0disoft/fairyc/actions/runs/47341454178/job/145070085481)
Each trap-receipt case runs six progress/failure scenarios.
The nested-resource root checks parent mutation and active payload cleanup, with one extra
ASan+UBSan execution per compiler inside its low-profile case. These two executions are separate
from the native fixture report's sanitizer count. The
[v4 Linux Go receipt](https://github.com/0disoft/fairyc/actions/runs/39817319718/job/119959193676)
at `5f62c9c3e8d4ceeed8830c96b82215c96784ea29` records all 32 cases passing without skips,
plus both nested-cleanup sanitizer executions.
Existing v1/12-case, v2/24-case, and v3/28-case receipts remain historical. The
[v3 Linux Go receipt](https://github.com/0disoft/fairyc/actions/runs/39805612550/job/119918006715)
at `7f7362b87c231c30ea89f3907396957f0d599032` records all 28 cases passing without skips.
The Go suite command and runner count are unchanged, and no native tests are
repeated.
The explicit Bash shell preserves pipeline failure if either the Go suite or receipt checker fails.

Local CI helper checks: `go test -count=1 ./.github/scripts/evidence` (PowerShell 7 runs the workflow blocks).
Workflow syntax: `actionlint` from the repository root.

Local Windows cache-only measurements:
`go run -mod=readonly ./tools/dev/fairyc-windows-host-smoke --cache-measurements-only`.
This mode builds a standalone compiler, then reuses the process-cache, edit-invalidation,
persistent cold/warm, and bounded-growth measurement oracles. It writes four validated JSON
receipts to stdout with the same labels as the full measurement lane and removes its temporary
workspaces and compiler. Compiler construction is outside the recorded durations. It does not
run native or Atlas smokes, and neither workflow selects this mode automatically.

## Local locked-workspace compatibility regression

Run `go test -mod=readonly -count=1 -v ./internal/cli -run '^Test(Preview6LockedWorkspaceCompatibility|RetainedSDKLocked.*Compatibility|Stage090LockedVectorWorkspaceCompatibility|LockedSDK.*|UnlockedWorkspaceRefreshes.*SDK.*)$'`.
The tests start from the [frozen workspace](internal/cli/testdata/compatibility/README.md)
with its original `fairyc-language/20` manifest and replay the preview.6 and
stage0.87 locks on the same sources. Locked check,
semantic test and build must preserve the inputs. Editing the source with a
stale lock must prevent executable publication. The SDK selection tests also
cover the optional vector import in a test and reject missing SDK versions and
mismatched source digests. Native cases build and run the
development and release outputs on Windows AMD64 with MSVC or Linux AMD64
with GCC or Clang.

SDK `0.1.0` adds locked native coverage for the stage0.89 and stage0.90 core
bundles and the stage0.90 vector bundle. Run
`go test -mod=readonly -count=1 ./internal/sdkstdlib ./internal/languageserver`
for bundle digest and SDK source navigation coverage.

SDK `0.2.0` adds `go test -mod=readonly -count=1 ./internal/cli -run '^TestSDKInfo'`
for the versioned inventory, its independence from workspace state, and the
separation of compiler symbol admission from recorded SDK execution evidence.
The locked compatibility test builds and runs the frozen SDK `0.1.0` lock.

SDK `0.3.0` adds `go test -mod=readonly -count=1 ./internal/cli -run '^Test(SDKFormatI64Decimal|SDKIntegerAppendCompatibility|I64Console.*)$'`.
The tests cover signed boundaries, output preservation on short buffers and
subviews, absence of foreign calls in the formatter, append counts, and
stdout/stderr bytes in both native build profiles. The locked compatibility
test builds and runs the frozen SDK `0.2.0` lock. The unlocked migration test
checks that it resolves to a new SDK version, source digest, and instance ID.

SDK `0.4.0` adds `go test -mod=readonly -count=1 ./internal/cli -run '^TestSDKUTF8Detailed'`.
In both native build profiles it compares the detailed and legacy UTF-8 APIs
with Go's `unicode/utf8`, using valid, malformed and truncated input views.
It also checks that the detailed result keeps a loan on the byte owner.
The raw C text-view probe checks the detailed scanner's status and prefix,
including empty input and invalid pointer arguments. The locked compatibility
tests build and run the SDK `0.3.0` core and vector fixtures.

SDK `0.5.0` adds `go test -mod=readonly -count=1 ./internal/cli -run '^TestSDKRecordReader'`.
The native fixtures exercise exact limits, read-ahead across records, empty and
unterminated records, bounded recovery after oversized records, and failed
reads at record boundaries, mid-record and while skipping. For the same 100
two-byte records, the native read probe counts 201 calls with a one-byte scratch
slice and 14 with a 16-byte slice, including EOF. The locked compatibility tests
also replay the SDK `0.4.0` core and vector locks.

SDK `0.6.0` adds `go test -mod=readonly -count=1 ./internal/cli -run '^TestSDKFileRemoveUTF8'`.
The native profiles remove UTF-8 paths including a path longer than 260 characters,
reject empty, NUL-containing and oversized paths, and verify missing, existing and
permission-denied errors. The permission case uses a read-only Windows file or an
unwritable parent directory on unprivileged Linux. The test also checks legacy
CStr removal, premature EOF progress and a directory entry's required buffer size.
The locked compatibility tests replay the SDK `0.5.0` core and vector locks.

SDK `0.7.0` adds `go test -mod=readonly -count=1 ./internal/cli -run '^TestSDKVecPushWithinCapacity'`.
The native profiles cover zero, spare and full capacity, slot reuse after pop,
the original value on failure, and reverse-order resource cleanup.
An allocator probe observes zero heap calls from bounded insertions and a heap
call from ordinary growth. The tests also exercise the stable CLI and reject
insertion during a live element loan. The compatibility suite replays both
SDK `0.6.0` bundles and checks that only the vector digest changes upon upgrade.

SDK `0.8.0` adds `go test -mod=readonly -count=1 ./internal/cli -run '^TestSDKJSON'`.
The native fixtures exercise token ranges, full document grammar, all three
limits, UTF-8 and escape error locations, and preservation of caller output
on failed decoding. The lock fixture tests JSON with and without the vector
module, changed editor imports, and the scope of test-only imports. The
compatibility suite also builds and runs both retained SDK `0.7.0` bundles.

SDK `0.9.0` adds prepared saves to `TestSDKUTF8FilePublication`. It checks
first publication, replacement with empty content, invalid views, an
existing staging file, and staging preservation when replacement fails.
`TestTaskManagerPreparedSaveFaults` on Windows and
`TestTaskManagerLinuxPreparedSaveFaults` on Linux run the SDK-backed example
through injected create, write, sync, close and replacement failures. The
combined write and close failure checks both native errors and the partial
staging bytes. The locked compatibility tests replay all four SDK `0.8.0`
bundles. Power-loss durability requires separate evidence.

SDK stage0.89 adds `TestSDKAppendLowerHex` for transactional append and error
precedence in both native profiles. `TestSDKFileBufferExecution` additionally
covers bounded reads from the current cursor, zero and exact limits, a
multi-window read, and the excess-byte and file-error paths. The older SDK
fixtures remain unchanged and `TestRetainedSDKBundleDigests` checks
the retained core and vector bundle hashes.

SDK stage0.90 adds `TestSDKUTF8FilePublication` for exclusive creation,
first publication, replacement, invalid views, native errors and preservation
after failure. Run it with `go test -mod=readonly -count=1 ./internal/cli -run '^TestSDKUTF8FilePublication$'`
on Windows with MSVC and Linux with GCC or Clang. It exercises both build profiles.

## Local SDK 1.0 candidate check

Run on Windows AMD64 with MSVC and Linux AMD64 with GCC or Clang:

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^Test(SDKContractCandidate|SDKCandidate|Preview6LockedWorkspaceCompatibility|RetainedSDKLocked.*Compatibility|Stage090LockedVectorWorkspaceCompatibility|SDKJSONRetainedLocks)'
```

Run `go test -mod=readonly -count=1 ./internal/lockfile` for writer exclusion, stale
pin rejection, retry and unchanged updates. For all four SDK shapes, the check compares the public inventory and exact
source fingerprints, verifies and migrates a `0.9.0` lock, executes the
stable SDK in both native profiles, and reproduces the original lock bytes
when switching back. The older locked fixtures go through the current CLI
without re-pinning. The [independent package release check](#local-independent-package-release-check)
also builds the replayed consumer after switching its SDK pin.

For Brownie C, use an isolated committed snapshot and the locally built Go
Fairy C compiler. Run `check --locked` and `build --locked` with the original
lock. Then run `experimental sdk-pin 1.0.0`, `check --locked` and
`build --locked` in the snapshot. Run Brownie C’s platform-specific CLI contract
checks with the resulting executable in its own isolated environment.
The source digest in the SDK pin must match
the baseline. Pin back to `0.9.0` and compare the complete original lock bytes.

### Ubuntu 24.04 native toolchain baseline

Provision the [reference native toolchains](docs/abi/linux-toolchain-v0.md#provisioning)
on Ubuntu 24.04 AMD64. Run from the compiler checkout with Go available.
Each probe exposes one C compiler to `fairyc` and checks the compiler
reported by `doctor` before replaying the locked workspaces.

```bash
set -eu
test "$(getconf GNU_LIBC_VERSION)" = 'glibc 2.39'
go_exe=$(command -v go)
scratch=$(mktemp -d)
"$go_exe" build -mod=readonly -o "$scratch/fairyc" ./cmd/fairyc
for compiler in gcc clang; do
    case "$compiler" in
        gcc) compiler_exe=/usr/bin/gcc-13 ;;
        clang) compiler_exe=/usr/bin/clang-18 ;;
    esac
    toolchain="$scratch/$compiler"
    mkdir "$toolchain"
    ln -s "$compiler_exe" "$toolchain/$compiler"
    for tool in getconf as ld; do
        ln -s "$(command -v "$tool")" "$toolchain/$tool"
    done
    doctor=$(PATH="$toolchain" "$scratch/fairyc" doctor)
    printf '%s\n' "$doctor" | grep -Fx "compiler: $compiler"
    PATH="$toolchain" "$go_exe" test -mod=readonly -count=1 -v ./internal/cli \
        -run '^Test(Preview6LockedWorkspaceCompatibility|RetainedSDKLocked.*Compatibility|Stage090LockedVectorWorkspaceCompatibility|LockedSDK.*|UnlockedWorkspaceRefreshes.*SDK.*)$'
done
```

The local Ubuntu 24.04.5 AMD64 run at `da02c4ba` passed with glibc 2.39,
GCC 13.3.0 and Clang 18.1.3. Both configurations passed the `stage0.87`
and `stage0.88` locked builds and executions in development and release.

### Compare the published CLI with a local candidate

Set `FAIRYC_PREVIEW6_BASELINE` and `FAIRYC_COMPAT_CANDIDATE` to the absolute
paths of the two compiler executables. On Windows AMD64, use the compiler
from the verified [preview.6 ZIP](docs/ops/release.md#published-windows-amd64-preview).
On GNU Linux AMD64, build the baseline from release commit
`740fa587075c1714bee5744090096bf511bb49c5` in a clean Git checkout. Use a
candidate built from the revision being reviewed.

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestPreview6PublicCLIParity$'
```

The test runs each executable in a separate copy of the frozen workspace.
It compares locked check output and exact JSON bytes for test discovery
and reports. Both executables must build and run the fixture in development
and release, propagate its nonzero program status, and preserve the source
files and lock. The comparison requires local native build tools. Ordinary
test runs skip it when both executable paths are unset.

### Compare candidate workspace check JSON with Go

On Windows AMD64 with MSVC, set `FAIRYC_RUN_PARITY_INTEGRATION=1` and run
`go test -mod=readonly -count=1 -v ./internal/cli -run '^TestCandidateCheckJSONParityWindows$'`.
The test builds the authored Windows dispatcher for local execution.

On Linux AMD64, follow the [candidate bootstrap procedure](docs/architecture/candidate-linux-cli-v1.md#preparing-and-building),
set `FAIRYC_CHECK_JSON_CANDIDATE` to the absolute path of its CLI, and run
`go test -mod=readonly -count=1 -v ./internal/cli -run '^TestCandidateCheckJSONParity$'`.
Both tests compare the supported report bytes, exit status, stderr and lock
contents with Go. They also check invocation failures and the candidate's
handling of diagnostics outside the JSON preview.

### Check existing locks with an installed release

Verify and extract the [published archives](docs/ops/release.md#published-linux-and-windows-amd64-preview).
Set `FAIRYC_RELEASE_COMPILER` to the absolute path of the extracted compiler,
then run from the repository root:

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestReleaseInstalledLockedWorkspace$'
```

The stage0.87, stage0.88 and stage0.89 locks must pass `check --locked` and `test --locked` on the
frozen `fairyc-language/20` sources. The test builds and runs the resulting
native executable in development and release, checks both `fairyc run` paths,
and verifies that the workspace inputs and lock bytes are unchanged. The test
also detects a rewrite of the lock with identical bytes. Repeat on Windows with
MSVC and on Ubuntu 24.04 with GCC and Clang selected individually.

The public `v0.2.0-preview.1` archives from `489190b8` passed on Windows AMD64
with MSVC 14.52 and Windows SDK 10.0.26100.0, on Ubuntu 26.04.1 under WSL2
with GCC 15.2, and in a local Ubuntu 24.04 container with glibc 2.39,
GCC 13.3, and Clang 18.1.3. All four toolchain runs passed both locks and
both build profiles.

The published `v0.2.0` archives from `7e1d43e1` are the baseline for v0.3.0.
Both historical locks passed in both profiles with Windows MSVC 14.52, WSL2
Ubuntu 26.04.1/GCC 15.2, and Ubuntu 24.04 with GCC 13.3 and Clang 18.1.3.
Each run produced `lines=4 matches=2` through the executable and `fairyc run`,
with unchanged inputs and lockfile.

## Local packet ledger regression

From `examples/packet_ledger`, run `fairyc test --locked` for the fixed cases
and `fairyc test --native --locked` in both profiles for native coverage.
`go run ./verify` compares 128 seeded inputs per profile with an independent
decoder. Pass `--full` for 1,024 cases per profile. The verifier builds and
executes both profiles locally on Windows AMD64 or Linux GNU AMD64.
[Packet ledger usage](examples/packet_ledger/README.md#randomized-local-regression)

## Local release example checks

After verifying and extracting the [Linux AMD64 candidate](docs/ops/release.md#package-a-local-linux-amd64-candidate)
or the Windows ZIP, point `FAIRYC_RELEASE_COMPILER` to the absolute path of
that compiler. From the repository root, run:

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestTaskManagerInstalledNativeSmoke$'
```

The task-manager test uses the installed CLI to build against a newly
generated lock in both profiles. It runs the same UTF-8 paths and arguments,
file operations and sidecar checks on Windows AMD64 and Linux GNU AMD64.
Repeat the Linux check with GCC selected and with Clang selected.

From a copy of `examples/packet_ledger`, run
`go run ./verify/main.go ./verify/corpus.go --full --fairyc <absolute-compiler-path>` to test
1,024 inputs and fragmented binary stdin in each profile. The verifier
uses the existing locked sources and runs the generated native programs.

## Local CMake consumer check

Set `FAIRYC_RELEASE_COMPILER` to the absolute path of the candidate compiler
and `FAIRYC_CMAKE` to the CMake 3.25 or newer executable. On Windows use an
x64 MSVC CMake configuration. On Linux set `CC=gcc` or `CC=clang` to select
the consumer compiler. Use an installed build tool for the CMake generator,
for example Ninja with `CMAKE_GENERATOR=Ninja`. Set `FAIRYC_RUN_C_ABI=1`
to include the separate direct C11 and C17 callers.

```text
go test ./internal/cli -run '^TestCABI(Installed(CMakeBundle|NestedCMakeBundle|ByteArrayCMakeBundle|IntegerArrayCMakeBundle|IntegerArrayBundle|NamedCMakeBundles|CXX23Bundle|Bundle)|(Byte|Integer)ArrayRecords|LibraryCXXReservedNames)$' -count=1
```

The check extracts the bundle to a relocated directory and builds and runs a
separate record consumer in ISO C11 and ISO C17 modes. The consumer checks
the compiler's reported standard for each build. Mismatched system and
compiler targets must fail during configuration. The test also compares the
header with the default two-file ZIP.
The ABI v4 checks compile independent callers for `u16[N]` and `i32[N]`
in both C standard modes and check that the interface comparison detects a
changed array length.
For C++23, use MSVC or set `CXX=g++` or `CXX=clang++` on Linux. The C++23
test links a relocated named ABI v4 bundle in a C++-only project and a mixed
C17/C++23 project. It calls scalar and record exports and checks that a
mismatched C++ target is rejected during configuration.

## Local Atlas effect review check

```text
go test -mod=readonly -count=1 ./internal/cli ./internal/atlasmap ./internal/semanticsnapshot -run '^Test(AtlasEffects|ExperimentalTestPlan|RegistryUpdateReview|RegistryPublishedReleaseOffline|StableReviewBundleInvocation|StableCheckJSON|WorkspaceCallV3|GenericCleanup|OrdinaryCleanup|AggregateSnapshotJoins|StableHelpInventory)'
```

The tests compare a locked baseline with a dependency that adds an effect.
They compare local and offline replay evidence, exercise accepted and denied
workspace publication, and trace ordinary cleanup calls back to their owners.
They also check that opaque foreign calls and indirect closure calls produce
partial reports, that concrete generic queries stay within the selected
implementation, and that the existing check JSON contract still passes.

## Local Linux AMD64 shared library check

Set `FAIRYC_CMAKE` to the absolute path of CMake 3.25 or later and select
an installed generator (for example `CMAKE_GENERATOR=Ninja`). Without
`FAIRYC_CMAKE` only the CMake consumer subtests are skipped. They configure
both default and named targets, compare SONAME, exports and dependencies,
and run an installed consumer after moving both the bundle and installation.
The offline checks reject altered CMake files even with updated member hashes.

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestCABISharedLibrary'
```

The Linux integration test uses a C11 compiler to link the shared library
and to build a second caller using `dlopen`. Both consumers run after the
bundle moves. The test checks exact exports, a flat record round trip,
loader receipt mismatches and offline verification. Other hosts cover
invocation and can verify an existing Linux AMD64 ZIP.
See the [shared library preview guide](docs/abi/linux-amd64-shared-preview.md).

## Local ARM64 CMake consumer check

```sh
go test -mod=readonly -count=1 ./internal/target ./internal/cdriver ./internal/cli -run '^Test(NativeCapabilitiesByHost|NativeSupportPolicy|NativeTargetSelection|LinuxARM64Toolchain.*|Doctor.*|OptInDoctorTargetInvocation|StableHelpInventoryOwnsTopLevelCommands)$'
node --test tools/linux-release/arm64-smoke.test.mjs tools/release-downloads.test.mjs
```

Check the host matrix, missing tools, package origin and separation of QEMU
from operator-confirmed physical validation. A native process alone leaves
physical validation pending. Follow the [physical installation check](docs/abi/linux-arm64-preview.md#preview-archive-and-physical-installation-check)
on a confirmed ARM64 machine.

Use the [ARM64 native or cross toolchain](docs/abi/linux-arm64-preview.md#source-cross-build-check)
and CMake 3.25 or newer. The fast emission contract runs on Windows and Linux.
The consumer tests run on Linux ARM64 or through QEMU on Linux AMD64.

```text
go test -mod=readonly -count=1 ./internal/cli -run '^TestARM64Preview(CXX23LibraryEmission|CommandContract)$'
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestLinuxARM64Preview(BuildAndConsumer|CMakeConsumers)$'
```

Both C11 and C++23 callers compile and link separately against a relocated
bundle. The check verifies the ZIP, scalar and record calls, a record passed
on the stack, and rejection of a mismatched compiler during CMake configure.
The installed ARM64 release smoke runs the consumer checks on the native host.
On Linux AMD64 or WSL AMD64, the [installed archive check under QEMU](docs/abi/linux-arm64-preview.md#installed-archive-check-under-qemu)
uses the packaged ARM64 compiler and language server. Its receipt identifies
emulated execution and leaves the physical installation gate pending.

## Local C11 and C++23 application parity

Run with x64 MSVC from its developer environment on Windows or GCC and G++
on Linux x86-64. Set `FAIRYC_RUN_CXX23_PARITY=1` for the native portion.

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestExperimentalWorkspaceEmitCXX'
```

The native comparison links both generated dialects against the same C11
trap object and runs the checked-operation fixtures. It also links both
callers against one separately compiled static C library and compares the
four admitted integer types across the call boundary, stdout, stderr and
exit status. The source-only checks cover C linkage, alias coalescing, and
rejection of unsupported signatures and calls without an unsafe scope.

## Local C library interface comparison

Set `FAIRYC_RELEASE_COMPILER` to the built compiler and run:

```text
go test ./internal/cli -run '^TestCABI(InstalledInterfaceReport|InterfaceDiffWithoutWorkspace|VerifiedBundle|VerificationRejectsInconsistentInputs)$' -count=1
```

The test builds named bundles with and without reports, then compares
reports for private implementation changes, signature changes, nested
array length changes, and added or removed exports.
The verification tests compare all three receipt hashes against the ZIP and
reject a mismatched export list. Set `FAIRYC_RUN_C_ABI=1` to also exercise
native rejection of inconsistent headers and archive symbols.

## Local build and edit baseline

Use the [build and edit measurement procedure](docs/benchmarks/build-edit-baseline.md)
on Windows and WSL. The opt-in tests record build phases, retained check cache
bytes and the p95 of versioned diagnostic publication. The existing footprint
runner separately measures real compiler processes and verifies their program output.

## Local independent package release check

Run `TestRegistryPublishedReleaseOffline` on Windows and Linux. Set
`FAIRYC_RELEASE_COMPILER` to the absolute path of the locally built Go CLI
to also compile and execute the restored package on each host. For a
cross-host exchange, point `FAIRYC_REVIEW_EXCHANGE_DIR` at the same empty
directory on both platforms before the first run. Once both hosts have
exported, run `TestReleaseInstalledCrossHostSingleReview` on both hosts.

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestRegistryPublishedReleaseOffline$'
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestReleaseInstalledCrossHostSingleReview$'
```

The recipient begins with the same locked baseline and an empty archive
cache. The test checks the committed source digest and verifies that restoring
the approved package from the replayed cache produces a working locked build.

## Locked offline fetch preview and restoration

Run `go test -mod=readonly -count=1 ./internal/cli ./internal/packagesource -run '^Test(LockedOfflineFetch.*|StableHelpInventoryOwnsTopLevelCommands|RemotePackageCLIOfflineLockAndFailures|LockedSourceBundle|RegistryUpdateReview|RemoteSourcesRejectCaseAliases|VerifyTree.*|FetchedPackageCountsInstallationOnCancellation|Publish.*)$'`.
Check plan order, matching preview and install reports, missing cache and
busy workspace errors, and that a later destination conflict leaves an
earlier missing member unpublished.

## Local offline batch review transfer check

Set `FAIRYC_RELEASE_COMPILER` to the absolute path of the candidate compiler
and run on Windows and Linux:

```text
go test -mod=readonly -count=1 ./internal/cli -run '^(TestRegistryUpdateReview|TestReleaseInstalledRegistryUpdateReview|TestRegistryReviewWorkspacePromotionIsExclusive|TestRegistryReviewUsesNativeBuildSnapshot|TestStableReviewBundleInvocation)$'
```

The check compares both review commands with replay in a separate workspace
without a cache. It verifies the published digest, refusal to overwrite,
recipient trust policy, mismatched baseline, changed ZIP, invalid source
bundle and unreproducible report. It also checks that replay leaves the
recipient's workspace intact.
The installed CLI also publishes the replayed workspace, restores its remote
packages from the local archive cache with `fetch --locked --offline`, runs a
locked native build and executes the result.
The native-input case runs the same cycle with both native configurations, a
C bridge shared by Windows and Linux, and a Windows resource. It verifies
v2 input digests and refusal to publish after edits to the configuration, C
source or resource.
The input snapshot check also compares the build loaders' declared bytes and
digests with the sorted review inputs, including shared C files listed on both
platforms and the original compile order.

For cross-host validation, prepare an empty shared directory and set
`FAIRYC_REVIEW_EXCHANGE_DIR` to its host-local path on Windows and Linux.
Run `TestReleaseInstalledRegistryUpdateReview` on each host to export its
fixture. Then run `TestReleaseInstalledCrossHostReview` on each host to
replay the other host's export from an empty cache and build and execute the
published candidate.

The installed review test also exercises v3 with nested C headers, a binary
RC asset, an undeclared header and changed recipient inputs. With the same
cross-host exchange setup, run `TestReleaseInstalledCrossHostVerifiedReview`
on both hosts to verify, restore, compile and execute the other host's v3
review without populating the baseline cache.

## Local reviewed build handoff check

Run on Windows and Linux with the native toolchain available for the
producer fixture. Set `FAIRYC_RELEASE_COMPILER` to the absolute path of
the built standalone compiler:

```text
go test -mod=readonly -count=1 ./internal/packagesource -run '^TestReviewBuildHandoff'
go test -mod=readonly -count=1 -v ./internal/cli -run '^(TestStableReviewBundleInvocation|TestReleaseInstalledRegistryUpdateReview)$'
```

The recipient starts with only the handoff ZIP and verifies it using the
original receipt digest. The tests check original review and executable
bytes, repeatable packing, overwrite refusal and recipient directory
preservation. They also check rejection of changed locked, native and
executable inputs and of extra files. The
[CLI handoff contract](docs/cli/command-contract.md#stable-offline-review-bundles)
gives the equivalent manual procedure.

## Local locked build cache check

Run with native build tools on both Windows and Linux:

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^TestStableLocked(Build|Check)Cache'
```

The checks verify the shared MIR cache, executable output after private and
public dependency edits, recovery when a cache record is damaged, and
preservation of the previous executable on a stale lock.

## Local locked build receipt check

Set `FAIRYC_RELEASE_COMPILER` to the absolute path of the standalone compiler
and run this check on Windows and Linux:

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^(TestStableBuildJSONInvocation|TestReleaseInstalledBuildJSON)$'
```

It compares the receipt with the published executable, the exact lock bytes
and a retained SDK pin. It exercises both native input scopes and checks that
failed verification, a stale lock or unsuccessful publication produces no
receipt and preserves the previous destination and lock.

## Local editor project recheck

Run `go test -mod=readonly -count=1 ./internal/languageserver ./internal/workspaceloader ./internal/workspacecompiler`
on Windows and Linux. The workspace compiler suite needs the [native Linux
toolchain](docs/abi/linux-toolchain-v0.md) for its Linux execution tests.
The editor regressions cover independent projects,
overlapping source directories, disk changes missed by watchers, and
publication of pending document versions after cancellation. Multi-file edits
compare checked editor facts, definition ranges and ordered diagnostics with a
whole-workspace check. The limited check requires a verified prior analysis,
body-only edits and matching imports and configuration. Generic functions
and their importers are rechecked together. Cover graph reuse across
successive edits, removal and restoration of a specialization, and full
checks for changed declarations, imports and invalid bodies.
Unsynchronized overlays remain blocked until a valid full text update.

Run `go test -mod=readonly ./internal/languageserver -run '^$' -bench '^BenchmarkEditor(Generic|MultiFile)BodyEdit$' -benchmem`
to compare generic and multi-file edit latency and allocations with the same
syntax cache in both modes.

## Linux generated partition cache

Run `go test -mod=readonly -count=1 ./internal/cdriver ./internal/packagecache`
on Windows and Linux. The native Linux cases need the [GCC and Clang
toolchain](docs/abi/linux-toolchain-v0.md). On Linux AMD64,
the partition cache uses its v2 keys. For at least four generated partitions,
the system GCC driver with built-in specs can reuse objects after one observation
of the shared header and macro state. A miss compiles the captured partition
snapshot. The shortcut key admits the object only when the captured prefix
matches the observation. Runtime C, application C, Clang and custom include
environments use their full preprocessing or compilation paths.
Tests compare linked results with and without the cache, including an external
header change and a prefix change between the shared probe and compilation.

On a standard GCC installation, this benchmark compares cold and warm builds
with 2 and 24 partitions using the same C inputs in both modes.

```text
go test -mod=readonly ./internal/cdriver -run '^$' -bench '^BenchmarkLinuxGeneratedPartitionPreprocessing$' -benchtime=5x -count=3
```

## Language 21 workspace preparation (Linux AMD64 GCC)

Run `go test -mod=readonly -count=1 ./internal/cli -run '^Test(Prepare.*|MajorMigration|Migration.*)$'`.
The preview must leave no lock or output image. A failure in the second
profile must preserve the previous lock. Use the installed compiler in
`FAIRYC_RELEASE_COMPILER` for `TestReleaseInstalledLockedWorkspace` and set
`FAIRYC_UPGRADE_BASELINE_COMPILER` to the old executable for the upgrade gate.

## Local release candidate checks

From the source checkout, run `node tools/release-preflight.mjs` on Windows
and Linux before building release archives. It checks all six READMEs and the release
download guide against the checked-in published release metadata. It also checks
that the candidate CLI metadata matches the shared help inventory and requires the
selected Go CLI help, exit-code, and argument rejection tests to pass. It
requires Node.js and Go and runs without a native C toolchain.

To include the current published files in the local preflight, save both AMD64
archives and both `.sha256` files together and pass
`--verify-assets <download-directory>`. This uses local files and the same
checks as `node tools/release-downloads.mjs --verify-assets <download-directory>`.

Build the [stamped archives](docs/ops/release.md#operational-contract) from the
same clean commit. Verify both SHA-256 sidecars and the nine file hashes in
each fresh extraction. From the matching source checkout, run the complete
local check with Node.js, Go, CMake 3.25 or newer and a working native
CMake generator. Set `FAIRYC_CMAKE` if CMake is outside PATH:

```text
node tools/release-candidate-smoke.mjs --installed <absolute-extracted-directory> --release-version <tag> --revision <full-commit> --upgrade-baseline <absolute-v0.39.0-directory>
```

The command runs the CLI preflight and verifies the extracted file hashes, compiler revision, both
release stamps and LSP startup and shutdown. It runs the installation smoke,
the locked-workspace, cache-fallback and JSON diagnostics regressions, Task Manager, separately
compiled scalar and record C consumers, the relocated CMake consumer in C11
and C17, the C++23 CMake consumer, offline restoration, source bundle
round-tripping, offline C library bundle verification, and signed update review.
The AMD64 upgrade gate accepts a published v0.39.0 or v0.31.0 compiler for
the same host, identified by its pinned executable digest.
It verifies the migrated SDK lock through check, test, build and run, restores the original lock on rollback, compares
the old and new C ABI, links the old header with the new archive, and replays a
review ZIP and verifies a build receipt produced by the baseline. The library
verification gate also consumes C bundles created by the baseline. To reproduce the
two upgrade-specific gates against extracted compilers, set both
`FAIRYC_UPGRADE_BASELINE_COMPILER` and `FAIRYC_CABI_BASELINE_COMPILER` to the
absolute baseline executable path and `FAIRYC_RELEASE_COMPILER` to the
absolute candidate executable path:

```text
go test -mod=readonly -count=1 -v ./internal/cli -run '^(TestReleaseInstalledUpgrade|TestCABIInstalledLibraryVerification)$'
```
It also runs the source-level LSP
regression for SDK selection across unsaved edits and the full Packet Ledger
corpus in both build profiles. Each Go regression has its own timeout and
JSON event log, which is kept on failure. A successful run records each step
and its duration in the receipt. Logs and receipts are written to
`.cache/release-candidate-smoke-*/`.

To bind the smoke receipt to its archive, append
`--package-receipt <receipt.json>` using the host's packaging receipt.
Use the [candidate record commands](docs/ops/release.md#operational-contract)
to combine the two platforms and recheck the staged archives. Run
`node --test tools/release-candidate-record.test.mjs` for candidate identity,
missing evidence, archive mismatch, and command-line transfer checks.
An [AMD64 platform record](docs/ops/release.md#save-and-reuse-an-amd64-platform-check)
can be saved and verified independently before combining both platforms.
For the opt-in ARM64 package, follow the separate
[physical Linux ARM64 installation check](docs/abi/linux-arm64-preview.md#preview-archive-and-physical-installation-check).
`node --test tools/release-downloads.test.mjs` covers download section drift,
archive/sidecar mismatch, and mismatched smoke receipts.
`node tools/release-downloads.mjs --verify-assets <download-directory>` checks
the downloaded archives and sidecars against the published metadata.

Run once on Windows with MSVC and once each with GCC and Clang in Ubuntu
24.04. For the Clang pass, ensure `fairyc doctor` selects Clang and set
`FAIRYC_C_ABI_CONSUMER_CC=clang`. When validating in WSL, record the
distribution and the toolchain identified by `doctor`. Compare the Packet
Ledger results from each receipt and keep them with the original archives,
SHA-256 sidecars and packaging receipts.

The local stamped rehearsal at `2310dc80` passed the Windows package recheck
with all 18 steps and seven file hashes. The Linux archive passed its round
trip and seven file hashes. The extracted packages passed the installation,
locked-workspace, Task Manager, and full Packet Ledger checks on Windows with
MSVC, on Ubuntu 24.04 with GCC and Clang, and on Ubuntu 26.04.1 under WSL2
with GCC. All runs produced the same Packet Ledger results for development
and release (1,024 input cases and four fragmented-input cases per profile).

## Local Linux GNU scalar-generic CLI and cache regression

Run from a fresh Linux AMD64 checkout with GCC, Clang and the libcurl development
headers. Build the authored Linux candidate CLI and GNU build companion once,
then replay the same scalar and cross-package cache fixtures with
each C compiler in development and release.

```bash
mkdir -p .cache
go build -mod=readonly -o .cache/fairyc-bootstrap ./cmd/fairyc
go run ./tools/linuxworkspace --output .cache/generic-cli
(
  cd .cache/generic-cli
  ../fairyc-bootstrap experimental build-workspace --target x86_64-linux-gnu \
    --cc gcc --profile low --output build/fairyc
)
go run ./tools/linuxworkspace --output .cache/generic-companion --companion
(
  cd .cache/generic-companion
  ../fairyc-bootstrap experimental build-workspace --target x86_64-linux-gnu \
    --cc gcc --profile low --output build/fairyc-candidate-linux-build
)
cp .cache/generic-companion/build/fairyc-candidate-linux-build .cache/generic-cli/build/
go run ./tools/runtimepack --kind linux \
  --output .cache/generic-cli/build/fairyc-linux-runtime-assets.pack
FAIRYC_RUN_PARITY_INTEGRATION=1 FAIRYC_GENERIC_LINUX_CLI_DIR="$PWD/.cache/generic-cli/build" \
  go test -mod=readonly -count=1 -v ./internal/cli \
  -run '^TestCandidateGenericTransport(CLI|PersistentCache)$'
```

The tests verify the native output and seven scalar values in fresh companion
packets. The cache replay checks cold and warm processes, provider and caller
edits, corrupted entries, and rejected provider code. The Linux replay is opt-in.

## Repository Shape

cli-tool and monorepo validation must stay focused on repository shape and must not imply generated application source code.

## Linux AMD64 source debugging

Run `go test -count=1 ./internal/cli ./internal/cbackend -run '^TestSourceDebug'`
to check directives and Packet Ledger ELF line tables. Set
`FAIRYC_GDB=/usr/bin/gdb` for the same command on a host that permits
tracing child processes to check the breakpoint, caller lines and output.

## Linux AMD64 unchanged build

Run `go test -count=1 ./internal/cli ./internal/cdriver -run '^TestFinal'`
with GCC and GNU ld. Inspect the [development build comparison](docs/benchmarks/build-edit-baseline.md#locked-development-builds-of-file-search)
on the same host. Keep Windows acceptance separate.

## Incremental development builds

Run `go test -count=1 ./internal/cbackend ./internal/cdriver ./internal/workspacecompiler ./internal/cli -run '^Test(Development.*|IncrementalPartitionRuntime|PersistentSelectivePublication|SmallBuildCachePolicy)$'`
on Linux AMD64 with GCC. Run the [module comparison](docs/benchmarks/build-edit-baseline.md#development-builds-across-modules)
to verify executable behavior after both body and interface changes.

## SQLite ownership example

With the Ubuntu SQLite development package installed, run
`FAIRYC_TEST_SQLITE=1 go test -count=1 ./internal/cli -run '^TestSQLiteResource'`.
The native case checks seven traces in development and release, receipt
inputs, and preservation of the previous executable on a failed link.
The after-move case needs no SQLite installation. Check the manifest and
editor contracts with `go test -count=1 ./internal/linuxbuild ./internal/languageserver -run '^Test(LinuxLibraryArguments|ResourceMoveRelatedLocations)$'`.

## Documentation and board probes

For a documentation handoff, build both tools from the checkout. With
the docs-site dependencies installed, run from the repository root:

```sh
go build -mod=readonly ./cmd/fairyc ./cmd/fairyc-lsp
node tools/release-downloads.mjs
node --test tools/release-downloads.test.mjs tools/release-candidate-record.test.mjs
(cd docs-site && bun run check)
git diff --check
```

The site check covers navigation, executable snippets, Astro output,
root redirect, local references and anchors. Check repository Markdown
links and matching code fences separately. Keep the public release blocks
bound to the published metadata. Compare all six notice and license files
against the candidate inventories before promotion.

On Linux AMD64 with Clang and GNU binutils, exercise the
[x86-64 linker probe](examples/x86_64_board/README.md) and the
[RV64 object contract](examples/rv64_board/README.md):

```sh
go test -mod=readonly -count=1 ./internal/cli -run '^Test(X86Freestanding|RV64Board)'
```

With QEMU user mode and LLD available, set FAIRYC to the absolute compiler
path and run `sh examples/rv64_board/verify.sh`. Expect exit 42 for the
valid probe and 132 for each deliberate trap in both modes. Neither probe
certifies hardware startup. Follow the [release procedure](docs/ops/release.md)
for fresh Linux and Windows receipts tied to the same final revision.

## Browser frame input contracts

The manually dispatched Web candidate evidence workflow runs
`node tools/web-release/check-frame-contract.mjs` from the repository root.
It needs Go, Emscripten 3.1.69, Node with Web Crypto, unzip, Ajv 8.20.0
on the Node module path and TypeScript 5.9.3 on PATH. It checks the
[documented queries](examples/sprite_batch_v2/README.md#frame-input-discovery),
both profile schemas, mixed-profile rejection, checked Wasm calls and
the TypeScript consumer in a temporary workspace. This check needs no GPU.

The same workflow checks the [automated build commands](examples/sprite_batch_v2/README.md#automated-browser-builds)
against Fairy C 3.39 or later. It runs plans without external tools on
PATH, validates failure reports against the browser diagnostic schema,
corrects an invalid export from that report and links the verified plan.
The Node probes check the resulting bindings and sprite data. Hardware
pixel verification remains a separate check.

## Frames v2 consumer checks

Run the [three-profile comparison](examples/sprite_batch_v2/README.md#candidate-comparisons)
on verified builds. Keep CPU, real Worker and hardware pixel results
separate. The [two-module check](docs/ops/v3.40.0-brownie-handoff.md#reproduce-with-two-separate-modules)
also needs the reviewed Brownie engine and SDK. Record missing external
prerequisites explicitly. The [candidate measurements](docs/benchmarks/frames-v2-340/README.md)
are observations on one machine, not a portable timing threshold.

### Experimental RV64 system boot

With the [virt prerequisites](examples/rv64_kernel/README.md) on PATH,
run from the repository root with absolute compiler and firmware paths.

```sh
FAIRYC=/path/to/fairyc OPENSBI=/path/to/fw_dynamic.bin go run ./tools/dev/fairyc-rv64-boot >boot.json
```

Require 100/100 fresh boots per profile, a 10 MHz OpenSBI S-mode
handoff, one valid success marker and clean exit within ten seconds per
boot. See [ADR 0609](docs/adr/0609-rv64-virt-boot.md) for timing scope.

### Experimental batch v3

Run `go test -count=1 ./internal/cli -run '^TestV43Batch'`. From
[examples/batch](examples/batch/README.md), with a C11 compiler, unzip,
Emscripten 3.1.69 and Node, run
`FAIRYC=/absolute/path/to/fairyc sh verify.sh /absolute/new/directory`.
This runs six Linux C tests, emits Windows bundles, builds six Wasm
modules and the v2 control. For Windows compile native.c against each
Windows bundle using SOA=1 for soa, CULL=1 for cull, TRAP=1 for
checked_row and zero otherwise. Run each executable separately.
Serve the output directory on loopback. From a page at its root run
`await (await import('./verify.mjs')).run()` in Chrome. Save results for
three fresh browser processes. Check 0, 1, 3, 1000, 65536 and over-limit
counts, aliasing, first failed row, retained output, stale handles and
heap growth. Compare the paired 1000-row p95 medians with v2.

### RV64 supervisor timer

With the same environment as the RV64 boot test and llvm-objdump on
PATH, run from the repository root:

```sh
FAIRYC=/path/to/fairyc OPENSBI=/path/to/fw_dynamic.bin go run ./tools/dev/fairyc-rv64-boot --timer-irq
go test -count=1 ./internal/cli ./tools/dev/fairyc-rv64-boot -run '^Test(RV64|V4Execution|IRQ|BootTranscript)'
```

Require one development and one release boot within 60 seconds each.
Check the [UART and interrupt counters](examples/rv64_irq/README.md),
S-mode, 10 MHz clock, successful register checks and clean shutdown.
Reject unexpected instructions and locking helpers. Repeat the original
boot command without the flag for 100 polling boots per mode.

### Shared WebGPU sprite submission

Run `go test -count=1 ./internal/layout ./internal/interpreter` and
`go test -count=1 ./internal/cli -run '^Test(V45WebGPU|V310MoveXFrame|V4Execution)'`.
Follow [the GPU host procedure](examples/webgpu_submit/README.md) for
native and Chrome readback. Require all 4096 pixels and the two RGBA
hashes to agree. Report the adapter and backend. Track D3D12 and Firefox
GPU results separately. Worker checks cannot establish a GPU pass.

### Engine math and SIMD128

Run `go test -count=1 ./internal/cli -run '^Test(V46|V43Batch|V258Typed)'`
and the [paired native and Wasm harness](examples/engine_math/README.md).
Require matching status and f32 results including tails. Check trap and
status kernels still select scalar. Assess each target independently
against the [two-workload gate](docs/benchmarks/engine-460/README.md).

### Supervisor page and long-mode probes

Run `go test -count=1 ./internal/cli -run '^Test(RV64|X86Freestanding|PageBoard)'`.
Follow the [Sv39](examples/sv39/README.md) and
[Limine](examples/x86_64_kernel/README.md) runners independently with
fresh absolute output paths. Require both development and release images
to pass their exception traces. The x86 object link probe alone does not
exercise the IDT. Recheck the RV64 polling and timer runners separately.

### Range frames (experimental)

Run the [native and Worker checks](examples/frame/README.md) with a fresh
absolute directory. Recheck all four widths, both layouts, the old batch
tests and structured capture rejections. Measure sequential and parallel
execution separately for each workload before enabling a host policy.

### Installed consumer rehearsal

Follow the [Linux consumer procedure](tools/consumer-v4/README.md).
Check the archive independently, then compare report.json to the
actual binaries, raw boot samples, diagnostics, browser captures and
native replay. A local pass does not qualify a physical board, a
different platform, an independent operator or a stable release.

### Candidate decision integrity

Run `node --test tools/release-consumer.test.mjs tools/release-candidate-record.test.mjs`
and follow the [review procedure](tools/consumer-v4/README.md#reviewing-a-candidate-410).
Validate the output against [fairyc.decision/v1](tools/consumer-v4/decision.schema.json).
Test missing inputs, mixed compiler and SDK versions, reused logs, changed
device descriptions, withdrawn results and archive substitutions. Preserve
the original consumer report. Only the separate external counts describe
reviewed external evidence. A successful verification cannot change channel.

### Windows and Ubuntu portable consumers

Use [the portable checks](tools/consumer-v4/README.md#portable-host-installation-411).
Dispatch Frontend with mode windows-full and empty candidate_sha on the
candidate ref. Check all twelve CLI shards, all four proof groups, core,
native smoke and the separate consumer job at that SHA. Verify the ZIP
digest, inspect each report lane and test rejection of a changed archive.
Keep independent operator and hardware qualification separate. On Ubuntu
exercise install, removal and rollback with the same isolated user paths.

### Execution witness and offline model evaluation

Use `go test -count=1 ./internal/mir ./internal/repair ./internal/languageserver`
and `go test -count=1 ./internal/cli -run '^Test(V412|V4Execution|V4SDK)'`.
Build fairyc and fairyc-lsp together. Run the consumer diagnostics script
from an empty working directory with FAIRYC set to the compiler path.
Compare both JSON schema versions, all local locations and UTF-16
editor positions across open, repair and revert. Validate the
[task bank](tools/agent-eval/README.md) separately. A reference pass
cannot count toward the model gate.

### Independent native game and web parity

Run `node --test tools/consumer-v4/loop.test.mjs tools/release-consumer.test.mjs`
and follow the [native game instructions](tools/consumer-v4/README.md#independent-two-sprite-loop-415)
from the extracted kit. Record native.json, both surface captures, web.json
and comparison.json. Keep platform-specific SDK availability separate from
the existing dawnReplay result.

### 1080p sprite and visibility rehearsal

Use the [mixed scene procedure](examples/scene/README.md) for native
boundary checks, report tests, a pilot and five separate browser runs.
Run the existing FGP1 and FGP2 checks separately. Retain the device,
raw samples and per-process p99 values. Record GPU timestamps as
unmeasured when unavailable. Browser callback intervals do not certify
physical display timing.

### RV64 timer with Sv39

Use the [combined workload and negative controls](examples/rv64_mixed/README.md).
Run `go test -count=1 ./internal/cdriver ./internal/cli ./tools/dev/fairyc-rv64-boot -run '^Test(RV64|PageBoardContracts|V4Execution|IRQ|Mixed|BootTranscript)'`.
Require 100 successful boots per mode, exact interleaving of 70 timer
events and five page faults, 64 ordered dequeues, six drops and both
frames reclaimed. Keep the timer-only, Sv39-only and polling checks
separate. No QEMU observation qualifies a physical board.

### IRQ telemetry and repeated IDT regression

Use the [mixed measurement protocol](examples/rv64_mixed/README.md#irq-measurements)
and [x86-64 repeat procedure](examples/x86_64_kernel/README.md#repeated-regression).
Check 100 fresh boots per profile in each emulator. Preserve uninstrumented
mixed kernel behavior. Run the trace negative controls and
`go test -count=1 ./tools/dev/fairyc-rv64-boot ./internal/cdriver`.
Physical captures have their own pre-approved profile and manual review.
When no board is present, keep physicalBoard at not-run.

### v4.19 support review

Run from a clean checkout with a fresh absolute work directory. Use the
consumer prerequisites and trusted archive digests. Preserve raw logs and
review the operator identity separately. No invocation approves a release.

```sh
sh tools/consumer-v4/package.sh "$work/pkg"
bash tools/consumer-v4/full-linux.sh "$work/linux"
sh tools/consumer-v4/restore.sh "$previous" "$previous_sha" "$work/pkg/fairyc-consumer-linux-amd64.tar.gz" "$candidate_sha" "$work/cycle"
node tools/release-web-record.mjs run "$(git rev-parse HEAD)" "$work/web.json"
gh run view "$run" --json headSha,workflowName,url,status,conclusion,jobs > "$work/windows.json"
node tools/release-support.mjs "$work/pkg/kit" "$work" > "$work/support.json"
```

Use the Frontend windows-full run. Omit unavailable inputs. Keep the raw
scene plan and five trials in fullScene, independent receipts in
cycle/evidence/external and any official two-platform transfer under transfer.
The Linux cycle removes each private installation, reinstalls the prior kit
and checks its manifest, binaries, SDK metadata, shader, Dawn and firmware.
Shared external dependencies stay pinned. This does not exercise replacement
of system packages. The installed archive and upgrade gate uses the separate
release candidate verifier. A missing required result holds distribution.
Optional lanes remain experimental even on success. A manual review must
check raw evidence, device scope and operator independence before promotion.

### v4.20 Brownie engine control

Use a clean Brownie checkout at b2e7fdd0c3393e1787552c59dcda6bde8f2bd185
and its reviewed Linux 3.70 development bundle containing engine, native,
reference and web. Use Node 26, a C11 compiler and a fresh work directory.
Use the extracted Linux kit from the same Fairy candidate as the support review.

```sh
mkdir "$work/brownie"
node tools/brownie-baseline/run.mjs "$brownie" "$bundle" "$work/brownie/control.json"
node tools/brownie-baseline/review.mjs "$work/pkg/kit" "$work/brownie" > "$work/brownie-review.json"
node --test tools/release-brownie.test.mjs tools/release-support.test.mjs
```

The recorder checks pinned receipts, staged sources, lock, host inputs,
toolchain and binaries before running the public tick API and scalar Wasm
on the same 33 cases. The reference profile has no stream requirement.
Review the control digest independently before changing the pinned corpus.
Use a new directory for retries. The producer never writes to the SDK.

Optional native, reference and scalar observations each use a profile-named
.json and .bin pair. See compare in tools/brownie-baseline/review.mjs for
the receipt fields. Only observed equivalence is compared. The supplied
engine, host, lock and option hashes are declarations pending an independent
build verifier. Neither matching rows nor game consumption qualify a rebuild.
The Brownie adoption decision stays on hold independently of Fairy distribution.
A Linux revision marker indicates an unfinished run. A failed marker records
a nonzero exit. Discard interrupted work directories before a fresh attempt.

### v4.21 chained migration

Run the migration tests and the Linux kit against the reviewed control.
Use the Brownie 3.70 assembly from the previous step and the dependency
catalog from Brownie commit d7a4c2ad. The recorder pins the catalog and
engine digests and checks two fresh directories for identical reports and
unchanged source, manifest and lock bytes.

```sh
go test -mod=readonly -count=1 ./internal/frontend
go test -mod=readonly -count=1 ./internal/cli -run 'Test(Prepare.*|.*Migrat.*|V4.*)'
node tools/brownie-baseline/migration.mjs "$work/pkg/kit/bin/fairyc" "$work/brownie/control.json" "$brownie" "$bundle/engine" "$work/migration.json"
```

The recorder preserves the compiler exit status. The pinned source currently
stops at the local edit identifier in expressions.fy. Treat this as a manual
review item. Use original line numbers directly only for byte-identical
assembled files. Keep consumer-owned source changes outside the control.

### v4.22 native Brownie rehearsal

The Linux kit includes fairyc-brownie. Use the v4.20 control, Brownie 3.70
bundle and matching source repository. Run at the clean Fairy candidate
checkout with GCC, GNU binutils, Node 26, jq, patch and rustc. Use separate
output directories for the two builds. Only the pinned language 21 source
snapshot and its exact regenerated lock are admitted.

```sh
kit="$work/pkg/kit"
mkdir "$work/objects"
"$kit/bin/fairyc-brownie" --native "$bundle/engine" "$work/objects/native"
"$kit/bin/fairyc-brownie" --reference "$bundle/engine" "$work/objects/reference"
bash tools/brownie-baseline/link-native.sh "$brownie" "$work/objects" "$work/linked"
bash tools/brownie-baseline/test-native.sh "$work/objects" "$work/linked" "$bundle/native"
node tools/brownie-baseline/record-native.mjs "$kit" "$control" "$bundle" "$work/objects" "$work/linked" "$work/brownie"
node tools/brownie-baseline/review.mjs "$kit" "$work/brownie" > "$work/brownie-review.json"
```

The [header](tools/dev/fairyc-brownie/fc5.h) defines a version 1 trusted
host boundary. Use only the header and object from the same output as
fc5.json. The manifest identifies the compiler adapter, SDK instance, engine,
lock, object, flags and private roots. The host supplies clock, cancellation
and lane functions and links the five pinned runtime components. The
reference build disables tree vectorization in both translation units.

The link script applies [the host adaptation](tools/brownie-baseline/native-host.patch)
to an isolated archive of Brownie commit b2e7fdd0. The host uses opaque
workspace and image storage. Internal instruction and function types never
cross the boundary. The adapter controls initialization, compilation, freeze,
analysis, execution, conversion and layout queries. Host admission and policy
checks still precede execution. Compile once per initialization and discard
failed images. Release the workspace after freezing. Retain the image at its
original address through all calls and allocate separate scratch per execution.
No external bytecode loader or arbitrary C import facility is provided.

Check both header identities, exported symbols, six-word events, short buffers,
reference traces, packaged Rust bindings and all 33 native and reference
observations. Keep the control unchanged. Treat these as local observations
until independent reproduction. The Wasm adapter and general build-lib
admission remain separate. Remove the rehearsal directory to undo the trial.

### v4.23 Brownie host observations

After the v4.22 commands, use the same Linux AMD64 kit, engine and linked
profiles. The additional object is an unoptimized probe, never a baseline
replacement. Discard the rehearsal directory to roll back.

```sh
"$kit/bin/fairyc-brownie" --native-o0 "$bundle/engine" "$work/objects/native-o0"
bash tools/brownie-baseline/test-observation.sh "$kit" "$work/objects" "$work/linked"
```

The adapter adds executionAudit to fc5.json. Start at vm::execute and
follow calls by qualified target. External targets are C link names.
Source byte ranges are half-open. The graph includes implicit drop edges
as modeled by the MIR effect pass, which can coalesce repeated drops of
the same type. Effects are conservative sets, not dynamic counts.
The three arithmetic helpers for admission, destination and projection
stride must have empty bounds. The VM, bulk reduction and record loops
must each retain both foreign observations as unknown. No link permission
proves an external implementation pure. The language 21 snapshot does
not acquire language 24 contracts. The separate [language 24 fixture](tools/brownie-baseline/host-poll/src/main.fy)
checks that effects --json --trace accepts the cadence calculation in
frame.update and rejects the host wrapper there with E7103.

The [probe](tools/brownie-baseline/observation.c) wraps only the two
imports at link time. Compare [the expected rows](tools/brownie-baseline/observation.events)
with GCC -O0, -O2 and the reference profile. Each row records clock
reads, stop reads and the six event words in header order. Cases cover
rejected admission, first poll before instruction Fuel, exhausted Fuel,
guest failure, then cancellation and coincident timeout for a nested call,
8192 bytes and 8190 bytes of three-byte records, followed by successful
record completion. The VM polls at tick zero and multiples of 16.
Byte scans use 256-byte intervals and the three-byte records use 255.
An expired clock short-circuits the stop read. Neither read adds guest Fuel.

The linked Brownie deadline and tick suites verify completed prefixes and
atomic tick publication. The [priority probe](tools/brownie-baseline/priority.c)
revokes the plan on the same clock read that reaches the deadline. The host
rechecks revocation first and leaves the result untouched. VM code 30 alone
does not distinguish these causes. This does not test Worker termination,
establish wall-clock bounds or prove a Fuel budget.

### v4.24 reviewed Brownie web build

Install the Linux consumer kit. Use the same locked 3.70 engine as v4.22,
the corresponding Brownie tools/web directory, Emscripten 3.1.69 (emcc,
emar, emnm), Node 26 and GNU patch. Run from any directory. The reviewer
supplies the lower-case SHA-256 of the exact [review list](tools/dev/fairyc-brownie/web370.json)
through a separate trusted channel. Do not authorize an input by hashing
the supplied list at build time.

```sh
"$kit/bin/fairyc-brownie" --web "$kit/share/brownie/web370.json" "$approved" \
    "$bundle/engine" "$brownie/tools/web" "$work/web-core"
```

Only the embedded review is eligible. Moving to new inputs requires a
reviewed kit update. The old positional adapter still admits only its
original snapshots. The new path stages verified files and publishes a new
directory only after both modules pass inspection. It does not need a
Fairy checkout, Go compiler, external bytecode or arbitrary host sources.
The movement patch still applies to a temporary JS copy. The scalar loader
still uses three checked substitutions. Neither changes Fairy Go code.
The clock counts polls. It cannot enforce a wall-clock deadline.

The web-build.json receipt identifies the adapter, engine, lock, SDK,
tool version, link and compile options, observed symbols and output hashes.
Each module must have no imports, fixed nonshared 16 MiB memory, a 4 MiB
stack and a 65,536-byte source limit. Check the scalar byte capacity too.

For the negative and integration tests run from the Fairy checkout.
Use a new candidate folder and a trusted Brownie 3.70 control bundle.
The SDK build itself never uses the old Wasm binaries. The verification
helper checks every newly built file against the control and carries over
only the remaining support files. Brownie build.json binds fairyRevision
to the **native control**. See web-build.json for the actual web adapter.
This mixed verification set is never a release candidate. The unmodified
Brownie suite additionally tests its old adapter rejection path, requiring
the historical checkout, Python, Rust, Playwright and Chrome.

```sh
bash tools/brownie-baseline/test-web.sh "$kit" "$bundle/engine" "$brownie/tools/web" "$approved" "$work/test-core"
candidate="$work/check"
mkdir -p "$candidate/.build/native"
cp -a "$bundle/native" "$bundle/reference" "$candidate/"
cp -a "$bundle/engine" "$candidate/.build/native/"
node tools/brownie-baseline/stage-web.mjs "$bundle/web" "$work/test-core" "$candidate/web"
(cd "$brownie" && python3 -B -c 'from tools.abi5.bundle import verify; from pathlib import Path; import sys; print(verify(Path(sys.argv[1])))' "$candidate")
```

Use absolute paths. Remove the disposable work directory to undo the run.

### v4.25 Brownie P0 decision and cost attribution

Use a freshly built Linux kit, the unchanged v4.20 control, the v4.21
dependency catalog, the v4.24 approved review digest and the corresponding
Brownie 3.70 checkout and bundle. Use the prerequisites of those steps
plus unzip. Run from the Fairy root with absolute paths to trusted inputs.

```sh
node --test tools/brownie-baseline/gate.test.mjs
bash tools/brownie-baseline/p0.sh "$kit" "$brownie" "$bundle" "$control" "$work" "$approved"
node tools/brownie-baseline/gate.mjs "$work"
```

The [local runner](tools/brownie-baseline/p0.sh) requires a new work
directory. A failed command or missing report stops the trial. The
[decision](tools/brownie-baseline/gate.mjs) checks compiler and adapter
identity, migrated source readiness, 33 native and reference observations
each, host interruption probes, and the reviewed 3.70 verification set.
A difference stops substitution. A successful command with decision hold
still prohibits promotion. Never mix a manually edited migration with
the original chain. The reference stream extension is unavailable.

The generic 21 to 22 converter renames colliding outer locals with
a fresh local_ prefix only for unambiguous bare references. Review
shadowed uses manually. Keep migration.json as the unmodified generic
preview. For the pinned 3.70 engine, migrate24.mjs applies
the first two verified conversions and checks the CLI effect plan before accepting allocation
for source_snapshot.duplicate and source_snapshot.freeze_wide when
moving to language 24. Both declarations cover Buffer ownership.
The runner checks the exact new source and lock hashes, locked build
inputs and effects before rebuilding all three Linux profiles. The
reviewedNative field identifies this conversion independently of the
generic preview. The web review continues to pin language 21.

Linux maps the inlined VM root to fc5_execute in object cost reports.
The host uses a full-row copy only for unconstrained bit patterns
(i64, u64 and index), then checks approved ranges. Mode 9 keeps the
existing lane math and dispatches before the other codecs. Exercise
signed ranges across zero and both extreme endpoints with test-native.sh.

The Brownie suite uses its native and reference controls alongside the
current web build. Keep the 58 SDK checks, 24 snapshots and nine named
replays separate from candidate library results. Each movement-only path
covers seven of 33 vectors. The 26 remaining inputs are unsupported.
The scalar replay uses pinned identical bytes and cannot independently
prove compiler provenance. Check Frames CPU cells and overflow rollback
with the checked batch binding. Independent review and a complete
candidate-native integration remain separate from these local checks.

For optional F09 measurements, use GNU objdump and set EM_LLVM_ROOT to
the directory containing llvm-objdump-19. Run on the same machine without
other heavy workloads. Cost results do not participate in the P0 decision.

```sh
bash tools/brownie-baseline/cost.sh "$work" "$measurements"
```

The [report](tools/brownie-baseline/cost.mjs) matches exact emitter
symbols to byte spans in the assembled Fairy sources. Never reuse a
symbol across builds. Null bodies indicate no matching standalone symbol.
Instruction bytes exclude metadata. Counts describe static calls and
relocations to host or trap helpers in relocatable objects, including
inlined code. Trap references do not count all checks or dynamic failures.
GCC stack usage is per function, including its compiler classification.
Wasm per-function stack is unknown. The module stack reservation is not
a measurement of stack use.

The move_x probe discards one warmup and records 30 samples in ns.
Linux thread CPU covers workspace preparation through scratch setup,
then 10,000 executions normalized per call. Plain and linker-wrapped
clock and stop counters run separately. Only the engine optimization
level changes between -O0 and -O2. Node elapsed times separate
preparation after source upload, copying 16,000 bytes into Wasm,
one 1,000-row batch and 1,000 individual calls. The batch includes
one JS crossing and internal checks and writes. It is not isolated VM
time. Compare link -O1 and -O2 with the same -O1 -fno-inline archive.
Neither timing nor size alone changes defaults. Discard the local
directories to undo the trial. No active Brownie install is modified.

### v4.26 fixed integers

From the root use a Linux AMD64 compiler, GCC, Emscripten 3.1.69,
Node 26 and unzip. Provide an absolute new output directory. The existing
Brownie 3.70 cell codec is checked by digest and copied into that directory.

```sh
go test -count=1 -mod=readonly ./internal/cli -run '^TestFixedInteger'
go test -count=1 -mod=readonly ./internal/semantic -run '^TestIntegerTransportBoundaries$'
bash tools/brownie-baseline/test-fixed.sh "$kit/bin/fairyc" "$brownie/tools/abi5/cell_codec.h" "$work/fixed"
```

The interpreter executes the [probe](examples/fixed_integer/src/main.fy)
after MIR encode and decode. Run the same probe in debug and release C
and the Wasm library. The separate C and Node consumers compare five
operations over every ordered pair of eleven values, including 22 zero
divisors. Never invoke the external codec with a zero divisor. Check the
error codes independently with BigInt. The web check calls actual Wasm
exports in Node. No GPU or Worker is involved. No Brownie policy, bytecode
or active SDK is changed. Delete the disposable output to undo the trial.

### v4.27 endian reads and borrowed workspace

Use Linux AMD64, GCC, the native LLVM toolchain, Emscripten 3.1.69,
Node 26 and unzip. Use a new output directory. See the
[read and lifetime contract](docs/adr/0614-endian-reads-and-borrowed-workspace.md).

```sh
go test -count=1 -mod=readonly ./internal/cli -run '^Test(Endian.*|BorrowedWorkspace.*|FixedScratch.*)$'
bash tools/brownie-baseline/test-endian.sh "$kit/bin/fairyc" "$work/reads"
```

The interpreter runs the numeric fixture after a MIR codec round trip.
The C and LLVM programs check numeric and ownership examples. Node
compares WebAssembly against DataView at offsets 0 through 7. The
scratch example uses raw cursor operations and requires a native host.
For the Brownie 3.70 control, run the v4.22 link and native tests on
the pinned engine and check abi5_composition for every input split,
capacity zero then one, consumed and produced counts, truncated header
and payload, and oversized frames. The reference profile lacks streams.
No Brownie installation, guest policy or public C signature is changed.

### v4.28 fixed-block aggregation

Use the v4.22 frozen native object and linked profiles from the same
checkout on Linux AMD64 with Go, GCC, GNU ld, objdump and jq. Run from
the Fairy root with a new output path. See [ADR 0615](docs/adr/0615-bulk-lanes.md).

```sh
bash tools/brownie-baseline/test-lanes.sh "$work/objects/native" "$work/linked" "$work/lanes"
```

The runner executes the Brownie 3.70 bulk suite, all 16-bit equality
masks, guarded tails, field offsets, forced scalar dispatch, fuel and
stop checks. It retains generated C and disassembly. Each medians.csv
row summarizes seven rotated samples of 20 executions per approved
64 KiB plan. The thread CPU times include the test wrappers and VM.
These are local comparisons, not release acceptance thresholds.

### v4.29 same-revision rehearsal

Follow the v4.19 support review with the previous kit and the v4.25
Brownie rehearsal from the same clean candidate. Keep the installed kit
under pkg/kit in the Brownie work directory before gate.mjs runs.
Confirm the native receipt and 33 comparisons before timing. With the
machine otherwise idle, run from the repository root on Ubuntu AMD64.

```sh
bash tools/brownie-baseline/compare.sh "$brownie" "$bundle/native" "$work/linked/native/libbrownie.so.5" "$work/performance"
```

The pinned 3.70 scalar and packet consumers compare results before
printing thread CPU ns per row or packet. The last two scalar labels
select range approval and batch mode (0 off, 1 on). Each of five fresh
process pairs alternates library order. Keep all 40 paired measurements
per condition. The separate wall probe measures preparation, in-process
transaction p95, throughput and process peak RSS for an increment rule
after four warmups. Library bytes exclude SDK assets. Compare medians
of run medians (or run p95 values). Hold for >5% regression reproduced
in at least three rounds, a >5% library size increase, or any mismatch.
A timing report alone never authorizes promotion. Record the mixed web
control separately. Restore the previous kit and approved SDK in new
slots, retaining the old lock, approvals and live sessions. Require a
new generation and reject cross-session handles before migration.

## Language 24 browser rehearsal

Use a clean consumer kit, the reviewed Brownie 3.70 control, its original
language 21 engine and web assets, Node and Emscripten 3.1.69. Set KIT,
CONTROL, ENGINE, BROWNIE and a fresh OUT directory to absolute paths.
The generic preview should stop for manual E7103 review. The second tool
checks a separate, pinned conversion with the reviewed effects.

```sh
set -e
t=tools/brownie-baseline
node "$t/migration.mjs" "$KIT/bin/fairyc" "$CONTROL" "$BROWNIE" "$ENGINE" "$OUT/preview.json" || test "$?" = 3
node "$t/migrate24.mjs" "$KIT/bin/fairyc" "$CONTROL" "$ENGINE" "$OUT/engine24"
bash "$t/test-web.sh" "$KIT" "$OUT/engine24" "$BROWNIE/tools/web" 29976e9819408c065cd4ec78de2d52117564211c515a0c87122823a20e5c8f87 "$OUT/web24" 24
node "$t/web24.mjs" "$OUT/web24" "$CONTROL" "$BROWNIE/build/web5/parity.json"
bash "$t/test-web.sh" "$KIT" "$ENGINE" "$BROWNIE/tools/web" 59b70400195013fdd1ec736b2998bac1d892a91cf749431536317c399d0d4bbe "$OUT/web21"
```

Run only freshly built local modules. Keep both web build reports.
The scalar rows must match the reviewed control. Malformed text must
preserve the active plan. This rehearsal does not promote a candidate.

## Paired Brownie language 24 rehearsal

At a clean checkout use the Linux AMD64 consumer kit built from the same
revision, the frozen Brownie 3.70 control manifest documented in
`docs/engineering/abi5-370-handoff.md` in Brownie, and its control JSON.
BUNDLE contains engine, native, reference and web. Use new WORK and COST
paths. Brownie's external verifiers need its normal Rust, Python, Node,
Playwright and Chrome environment. Keep Python assertions enabled.

```sh
set -e
t=tools/brownie-baseline
node --test "$t"/*.test.mjs
bash "$t/p0.sh" "$KIT" "$BROWNIE" "$BUNDLE" "$CONTROL" "$WORK" 29976e9819408c065cd4ec78de2d52117564211c515a0c87122823a20e5c8f87 --paired24
bash "$t/cost.sh" "$WORK" "$COST"
node "$t/gate.mjs" "$WORK" --paired24
```

The [pair review](tools/dev/fairyc-brownie/pair370.json) references both
independently pinned web inputs and supplies the native SDK and flags.
The candidate uses fresh native and reference libraries and both Wasm
outputs. Only the reviewed support files are reused. Equal Wasm bytes
are permitted. Check the adapter, target receipts and file hashes before
and after the external SDK, Chrome, reference and unpacked consumer runs.
The local pair report stays outside the SDK. Brownie's release verifier
still requires its original compiler and target. Keep the mixed control
rehearsal available by omitting the flag and using the original web digest.
Neither run authorizes promotion. Cost samples separate preparation, cell
copy, batch and individual calls and exclude Worker messaging.

## Brownie transition review

The published v3.30.0 archives and the 4.32.0 development kit have
different roles. Use a fresh WORK directory for one clean revision.
Run the v4.19 full Linux, Windows, portable restore and web checks in WORK.
Build the paired language 24 rehearsal in WORK/p0 using WORK/pkg/kit.
Keep the original approved Brownie 3.60 and 3.70 bundles from the
Brownie abi5-370-handoff document. Never use a live deployment directory.

```sh
set -e
t=tools/brownie-baseline
node --test "$t"/*.test.mjs
bash "$t/recovery.sh" "$WORK" "$BROWNIE" "$BUNDLE" "$PRIOR360"
# On an idle host, use one available logical CPU for all three sets.
taskset -c "$CPU" bash "$t/measure.sh" "$WORK" "$BROWNIE" "$BUNDLE"
node "$t/transition.mjs" "$WORK" >"$WORK/transition.json"
```

The transition tool runs the trusted local scalar replay. It recomputes
the paired result and three sets of five alternating comparisons. Any
set with a median regression above 5% in three or more rounds holds the
candidate. The same limit applies separately to library growth. Keep the
CPU results per row or packet, wall preparation and transaction p95,
throughput, peak RSS and archive bytes distinct. Invalid inputs stop the
review. Missing mandatory results or regressions hold it.

The archived C, Rust and Worker consumers exercise 3.60 → paired 3.70 →
3.60. The 100 Brownie deployment switches, generation isolation, rejected
approvals and delayed responses use a separately reproduced language 21
control. The paired SDK has no deployment approval. Never relabel a
verification-only receipt as an approved release. Retain the original
lock, approvals, session, kit and archive hashes in their own slots.

Place verified stamped platform records and archives under WORK/transfer
as linux.json and windows.json with their original archive names and
sidecars. The tag must match the kit product without the development suffix.
For an independent run use consumer-v4/decision.mjs with the release identity
and WORK/operator/external/independentOperator. Record the actual host,
raw game and boot traces and approved candidate switch and recovery log.
The input.bin JSON binds kitSHA256, pair (paired report SHA-256), consumer
(consumer archive SHA-256) and scenarios in order: game, boot,
approved-candidate-switch, rollback. Manual reviewers must independently
check operator identity, approval authority and the raw observations.
A manual-review result never publishes or switches a channel. Board, Windows
GPU and frame claims require separate measurements.

### Linux host library rehearsal

From the Fairy repository root, point FAIRYC at the absolute compiler path,
BROWNIE at the Brownie checkout and ENGINE at a fresh copy of the reviewed
language 24 engine from migrate24.mjs. Keep the source-only lock for the
original adapter in its own copy. The staging script checks the original
engine and lock digests before adding the reviewed C inputs. It uses the
pinned Brownie commit and existing host patches, with no Go adapter build.

```sh
bash tools/brownie-baseline/stage-host.sh "$BROWNIE" "$ENGINE"
(
  cd "$ENGINE"
  "$FAIRYC" prepare --host-library --all --dry-run --json
  "$FAIRYC" prepare --host-library --all
  "$FAIRYC" build-lib --host-library --release --locked --output build/libbrownie.so.5
  nm -D --defined-only build/libbrownie.so.5
)
go test -count=1 -mod=readonly ./internal/cli -run '^TestHostLibrary'
```

Check the ten BROWNIE_5 entry points, then run the existing Linux consumers
with LD_LIBRARY_PATH pointing at that build directory and compare the native
event stream. This path does not produce reference, browser or approval receipts.
Discard the isolated copy to undo the rehearsal.

### Linux ABI 5 transaction phases

Use a quiet Linux AMD64 host with GCC, Node 26, a trusted 3.70 native SDK
and two distinct shared libraries. For a compiler comparison, stage the
same reviewed engine and host inputs on both sides, including the matching
bridge from each revision. Keep the CPU, toolchain and optimization flags fixed.

```sh
taskset -c 2 node tools/brownie-baseline/phase-pairs.mjs "$SDK" "$BASE_SO" "$NEXT_SO" "$NEW_DIR"
node --test tools/brownie-baseline/phase-pairs.test.mjs
```

Each process discards four warmups and records 100 transactions. The wall
driver retains the existing preparation and transaction boundaries. A second
build with FC_PHASES adds two clock reads to distinguish compile, approval
(including digest copy), execution and teardown. Compile includes Brownie's
internal verification. The public ABI provides no separate verifier timer.
Small phases include clock overhead. Do not add independent percentiles.

Each mode alternates process order over 40 baseline/baseline and 40
baseline/candidate pairs. Files use mode, comparison, zero-based pair and
side (0 baseline, 1 comparison). The report retains median p95 values in
nanoseconds, the median of paired ratios and the count above 1.05. These
diagnostics do not replace the three sets in measure.sh or clear a hold.

### Standalone native verification SDK

Producer inputs are the pinned Brownie 3.70 checkout, the directory
containing the reviewed bundle.json, engine/ and web/parity.json, and the
original control.json from run.mjs. Use a clean Fairy commit, Linux AMD64,
Go, Git, GNU tar, gzip, patch, jq and the consumer prerequisites in
[the SDK guide](tools/verification-sdk/README.md). Keep output private.

```sh
node --test tools/verification-sdk/*.test.mjs tools/brownie-baseline/*.test.mjs
bash tools/verification-sdk/package.sh "$BROWNIE" "$BUNDLE" "$CONTROL" "$NEW_OUTPUT"
```

The producer stages the patched host once and seals compiler identity,
engine, SDK and all files in fairyc.verification-sdk/v1. Transfer the
archive and independently communicate both hashes from SHA256SUMS.
Follow the guide outside both repositories, with no Go or adapter on
PATH. Require exit zero and a new fairyc.verification-run/v1 report.
Reject changed files, extra binaries and incorrect pins. The output
is local diagnostic evidence only. Preserve the full consumer-v4 kit
for reference, web, performance and independent review.

### Language 24 Chrome and Worker verification

Use the full consumer kit, a fresh reviewed migrated engine, Emscripten
3.1.69, Node 26 with Playwright, installed Chrome and the pinned Brownie
3.70 bundle. This producer-side rehearsal still uses the web adapter.
The standalone Linux SDK does not include the web toolchain.

Set BUNDLE to the original bundle directory, CONTROL to its reviewed
control.json, BROWNIE to the reviewed 3.70 checkout and KIT to the full kit.
Use new absolute paths for WEB, GRANTS and REPORTS. The external Brownie
SDK owner supplies prepared grants. The following commands illustrate
their preparation with that SDK's own CLI.

```sh
set -eu
mkdir "$GRANTS" "$REPORTS"
for rule in move_x_v1 damage_v1 ledger; do
  set -- --fuel 5
  if [ "$rule" = ledger ]; then set -- --input-bytes 9; fi
  "$BUNDLE/native/bin/brownie" prepare "$BUNDLE/web/$rule.brc" \
    --output "$GRANTS/$rule" --require-proof "$@"
done
b=tools/brownie-baseline
node --test "$b"/*.test.mjs
bash "$b/test-web.sh" "$KIT" "$ENGINE24" "$BROWNIE/tools/web" \
  "$(jq -r .web24 tools/dev/fairyc-brownie/pair370.json)" "$WEB" 24
node "$b/web24.mjs" "$WEB" "$CONTROL" "$BUNDLE/web/parity.json"
pin=$(sha256sum "$WEB/web-build.json" | cut -d' ' -f1)
for run in 1 2 3; do
  node "$b/browser24.mjs" "$WEB" "$pin" "$KIT/bin/fairyc-brownie" \
    "$CONTROL" "$BUNDLE/web" "$GRANTS" "$REPORTS/$run.json"
done
```

Pin only a trusted local build. Never execute a submitted kit or recompute
trust from an external report. The loopback server uses fixed routes and
verified in-memory assets. Each fresh Chrome run requires cross-origin
isolation, 33 scalar results in both realms, cancellation, reapproval,
stale plan rejection, reset, overflow and atomic movement publication.
The movement modes use direct execution, two Workers or a single Worker.
Each mode checks dependent and alternating plans, partial failures and
Fuel exhaustion before timing independent additions.

In fairyc.browser-abi5/v1, movement times are microseconds per advance,
including transport. Four warmup pairs precede 36 alternating pairs for
1, 100 and 1,000 rows. Short samples average the stated number of
repetitions. Compare nearest-rank p95s. Require at least 15% improvement
at 1,000 rows and at most 5% slowdown at one row in every run before
considering a default change. No default is changed by the runner.

The separate typed series revisits three earlier outliers, one row from
the alternating session workload, 100 ledger rows with fuelBatch and
4,096 ledger rows with a session. Each side uses fresh plans, one warmup
and 100 measured ticks in milliseconds per round. Five rounds alternate
order. Compare the median of paired p95 ratios and inspect typedAssets.
The original host modules are shared. Identical runtime bytes measure
noise and cannot establish a compiler speedup. These diagnostics confer
no release approval or independent operator status.

### Published compiler and independent handoff

Use a trusted clean checkout with the publication tag and
[the publication index](docs/ops/published-release.json). TRANSFER must
contain both platform smoke records (linux.json and windows.json), both
original release archives and checksum sidecars. The release verifier
checks the records and installed identities. The producer also requires
the published archive hashes and exact tag commit. A matching product
string alone is insufficient.

```sh
set -eu
v=tools/verification-sdk
node --test "$v"/*.test.mjs tools/release-*.test.mjs tools/brownie-baseline/*.test.mjs
node "$v/published.mjs" "$TRANSFER"
bash "$v/package.sh" "$BROWNIE" "$BUNDLE" "$CONTROL" "$NEW_OUTPUT" --published "$TRANSFER"
```

This extracts only the reviewed Linux compiler from the release. It
never falls back to a local build. A prior release lacking the effect
planner or locked host library commands cannot complete this run. Keep
that failure and use a different output path for a development rehearsal.
Do not publish the partial directory. Never relabel a rehearsal as a
release. The SDK producer revision may postdate the compiler revision.

Give the sealed archive and separate pins to the operator following
[the handoff instructions](tools/verification-sdk/README.md#operator-handoff).
Keep an authenticated reference extraction as KIT. On the reviewer
machine use the original manifest pin and the separately received report
pin. HANDOFF is the returned directory, never a script to run.

```sh
node tools/verification-sdk/review.mjs "$KIT" "$MANIFEST_SHA256" "$HANDOFF" "$REPORT_SHA256" "$TRANSFER"
```

For development only, omit both the producer's --published pair and the
reviewer's last TRANSFER argument. The resulting subject is rehearsal.
Review uses fairyc.verification-review/v1 and refuses mixed subjects,
unknown files, stale locks and mismatched probes. Exit zero establishes
internal consistency only. It never asserts operator identity or approval.
Keep the original report, archive pins, device record and actual operator
log for the [external review](tools/consumer-v4/README.md#external-observations).
Only a real independent run may use decision.mjs --release with the
independentOperator lane. Browser diagnostics and performance holds
remain separate. No tag, installed file or release status changes here.

### Host build plan and timing baseline

Use Linux AMD64 with GCC and GNU ld. Run the CLI tests, including both
profiles, actual C consumption, dry-run immutability, toolchain and input
changes. The [host build explanation](docs/cli/stable-cli-contract-v0.md#explain-a-locked-host-build)
does not enable caching.

```sh
go test -mod=readonly -count=1 ./internal/hostlibrary
go test -mod=readonly -count=1 ./internal/cli -run '^TestHostLibrary'
```

Use two trusted, dependency-free, release or development locked inputs.
Use the cabi example from the CLI contract with a reference build/test.so
and the staged Brownie engine with build/libbrownie.so.5. Generate the
reference images and matching locks using the previous compiler on the
same machine. Use absolute CLI and workspace paths and new result directories
outside the workspaces. Keep the toolchain fixed and run sequentially.

```sh
node tools/brownie-baseline/host-build.mjs "$FAIRYC" "$SMALL" "$OUT/small" 30 development
node tools/brownie-baseline/host-build.mjs "$FAIRYC" "$ENGINE" "$OUT/engine" 30 development
```

Each set uses a new workspace copy with no existing output. First and
unchanged runs must match the reference bytes. The third appends a
comment to one declared C source, keeping the original lock. This measures
rejection after a real link, not the cost of a successful update. The
previous output must remain intact. OS caches are not flushed. Record
process wall time separately from GCC stage totals and keep each JSON
sample. Compare like profiles only. To measure release mode, supply release
locks and reference images and use `release` as the final argument.

### Linux host cache validation

Run on Linux AMD64 with packaged GCC and GNU ld supporting dependency
reports. Append `--cache` to each baseline command, using new output
directories. Each triplet has an isolated user cache. For N translation
units expect N preprocess calls throughout, N/0/1 compiles and 1/0/1
links. Require an unchanged image hit and exit 6 on the edit. Compare
wall-clock p95 with the previous development baseline on the same host.
Target at least 50% lower unchanged time and at most 5% higher first
time. Keep the cache opt-in even when the targets pass.

```sh
go test -mod=readonly -count=1 ./internal/cdriver ./internal/hostlibrary ./internal/cli -run '^TestHost'
```

### Host ABI review and strict checking

On Linux AMD64 with GCC, run the strict definition checks and compare
a disk CLI report with a versioned unsaved editor buffer.

```sh
go test -mod=readonly -count=1 ./internal/hostlibrary ./internal/cli ./internal/languageserver ./internal/mir -run 'Test(Host|ContractCleanup|AuditLegacyExecutionCleanup|Execution)'
```

Exercise the [strict host commands](docs/cli/stable-cli-contract-v0.md#review-and-check-a-c-host-abi)
with the same flag on both sides of the lock. Check that a conflicting C
prototype fails before linking and leaves the previous artifacts intact.

### Native host library consumers

Use the Frontend workflow mode `host-libraries` for both AMD64 runners.
The same command can run locally with GCC and a C++ compiler on Linux,
or Visual Studio 2022 17.11+ with x64 C++ tools and the SDK on Windows.

```sh
go test -mod=readonly -count=1 -v -run '^(TestHostOffsetConsumers|TestHostMSVC.*|TestMSVCNativeProfiles|TestMSVCLockEvidence|TestMSVCDefaultLibrariesFromLinkTrace)$' ./internal/lockfile ./internal/cdriver ./internal/hostlibrary ./internal/cli
```

Both consumer languages must observe `42 -2147483646 2147483647 -1`
for normal, lower boundary, upper boundary and overflow inputs in
both profiles. Only the public entry point is visible. Match each
artifact hash against its own local report. Require preservation of
the prior lock and artifact on link failure. Windows acceptance requires
loading the DLL through the generated import library on a real runner.

### Generated loader and Worker study

Use the trusted inputs, local Chrome, Playwright, Emscripten, control
bundle and three grants from the language 24 browser rehearsal. Use
an installed kit built from this revision and three new output paths.
The two web builds may each take several minutes. Run them serially
on a shared machine. The adapter allows twelve minutes for each link
driver including compilation of the two engine translation units.

```sh
set -eu
b=tools/brownie-baseline
node --test "$b"/*.test.mjs
go test -mod=readonly ./tools/dev/fairyc-brownie
go test -mod=readonly ./internal/cdriver -run 'TestBrowser|TestFrameV2Cache'
bash "$b/test-web.sh" "$KIT" "$ENGINE24" "$BROWNIE/tools/web" \
  29976e9819408c065cd4ec78de2d52117564211c515a0c87122823a20e5c8f87 "$LEGACY" 24
bash "$b/test-web.sh" "$KIT" "$ENGINE24" "$BROWNIE/tools/web" \
  54bc52cef96a1c9778c30694b7076533bb387cee74f039a4795702ed749a765b "$WEB" 24-loader
for dir in "$LEGACY" "$WEB"; do
  node "$b/web24.mjs" "$dir" "$CONTROL" "$BUNDLE/web/parity.json"
done
diff -rq --exclude=web-build.json "$LEGACY" "$WEB"
pin=$(sha256sum "$WEB/web-build.json" | cut -d' ' -f1)
node "$b/worker-study.mjs" "$WEB" "$pin" "$KIT/bin/fairyc-brownie" \
  "$CONTROL" "$BUNDLE/web" "$GRANTS" "$STUDY"
node "$b/worker-study.mjs" --summarize "$STUDY" >"$STUDY/recomputed.json"
cmp "$STUDY/summary.json" "$STUDY/recomputed.json"
```

The study saves the build receipt, reviewed control and raw runs.
Offline analysis checks the receipt against the reviewed link arguments,
adapter identity, loader and resource limits. It checks the eight typed
control assets against the sorted filename and digest pairs from the
pinned control build, derives candidate hashes from the receipt or the
unchanged control, and recomputes each saved mode and typed summary.
Reject inconsistent captures and repeat the study in a fresh directory. Three
fresh browsers check the 33 page and Worker vectors and lifecycle before
measuring direct, dual and single Worker modes. Each mode must satisfy
the movement budgets in **all three** runs. Eligibility covers only
contiguous independent rows under a single plan with worst-case fuel
reserved. Single rows remain serial by default.

G08 uses separate sessions for bytes (1 and 1,000 rows), same plan
(1,000 rows) and a fuelBatch trap (1 row). Each fresh browser records
five paired rounds of 100 ticks per side after warmup. Three groups of
forward, reverse, forward runs are interleaved with four original versus
original controls. Reversing order changes which side goes first, while
ratios always divide candidate p95 by original p95. Use the median of
the five ratios per run. Any control outside 0.95–1.05 or conflicting
forward and reverse classifications suspends the decision. Otherwise,
two or more group medians above 1.05 flag a repeated signal. Even then,
identical execution assets cannot establish a compiler regression.
A repeated signal on identical assets is marked `inconclusive-identical`
after checking control noise and order dependence.
Review the raw samples and machine load before acting. Local results
never satisfy independent operator acceptance.
