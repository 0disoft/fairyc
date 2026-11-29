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

## Frontend CI routing

`frontend.yml` first runs a lightweight changed-path check. Root Markdown, documentation and
agent-guide Markdown, example/editor/fixture READMEs, example/editor guides, and images under
`assets/brand/`, `docs/`, or `diagrams/` can skip compiler jobs when they are the only changes.
Mermaid files under `diagrams/` also qualify. Adding or modifying
`tools/windows-preview/verify-preview2.ps1` or `.github/scripts/test-windows-preview.ps1`
runs the Windows public preview ZIP job when the remaining changes are limited to documentation
or modifications to the path classifier and its tests. The job uses Windows PowerShell 5.1 to
download and verify the public preview.4 ZIP, require all 15 process checks, and confirm that a
corrupted copy is rejected before extraction or execution. Compiler jobs, including
the Windows CLI shards and Linux C differential, are skipped on this route.

Ordinary code, grammar, fixture, and example changes run Ubuntu Go frontend, Windows native
target smoke, and Linux C differential. The Windows core Go suite, 12 CLI shards, and four
candidate proof groups are reserved for the full route.

Windows build, runtime, SDK, and packaging inputs take the full route, including shared C
backend and native sources. The path rules in `.github/scripts/ci_changes.py` also send Go
dependency and Frontend CI routing changes to the full route. Removing a public preview
verification script or mixing its update with compiler inputs takes the full route.

The classifier reads the complete push diff or PR merge-base diff, including removed paths.
Tags, empty diffs, new branches, missing history, and failed classification take the full
route. Before publishing, run the full suite on the release candidate with an empty
`candidate_sha` manual dispatch or a candidate tag. The Measurements workflow retains its
scheduled and manual triggers.

The Go frontend jobs allow 30 minutes, with a per-package test timeout of 25 minutes.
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
`python -B .github/scripts/windows_cli_timings.py RUN_ID LOG_DIRECTORY` and save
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

`workflow_dispatch` also accepts an optional `candidate_sha`. An empty value keeps the full route
above. A nonempty value must be a full 40-character lowercase hexadecimal commit SHA other than
40 zeroes. That dispatch skips changed-path classification, the Go matrix, the separate Windows
parser groups, Windows CLI shards, and the Linux C differential job; only the existing `Windows native target smoke`
job runs, with its 10-minute limit. The job checks the input before checkout, checks out the
requested SHA, and fails if `git rev-parse HEAD` differs from it. This path is available only
after the workflow version and target commit are on the remote repository.

Each Windows-native attempt whose revision check succeeds writes a
`fairyc.windows-native-ci/v2` JSON receipt to the job log and step summary. It records
`sourceRevision`, `requestedRevision`, `workflowRevision`, `runId`, `runAttempt`,
`smokeOutcome`, `mixedStackOutcome` and `passed`; `passed` requires both outcomes to be `success`.
The same smoke execution writes `fairyc.windows-mixed-stack/v1` with ten low/optimized native
observations. The existing job removes stale output before the run and supplies its verified
checkout SHA. `windows_mixed_stack_evidence.py` requires that receipt SHA, current HEAD and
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

On the ordinary route, Linux C differential waits for Ubuntu Go frontend and Windows native
smoke to pass and accepts the intentional skips of the Windows CLI and candidate proof suites.
On the full route it still requires all compiler jobs to pass. The `native-c` job uses
`ubuntu-24.04` and provisions the
[reference Linux toolchain](docs/abi/linux-toolchain-v0.md) with
`.github/scripts/setup_linux_toolchain.sh`. Only missing compiler, development, linker, and sanitizer
packages are installed; GCC 13 and Clang 18 are exposed through a job-local PATH directory.
Package patch versions remain unpinned. The full native fixture command still validates actual
headers, linking, startup, and sanitizers; version preflight is not a replacement for that execution.

The Linux Go suite runs exactly once, with `go test -mod=readonly -count=1 -timeout 25m -json ./...` piped
into `python3 -B .github/scripts/linux_phase2_evidence.py`, which streams selected test output,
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
same Go suite; no job or repeated native invocation is added. A native Linux v5 receipt remains
pending. Each trap-receipt case runs six progress/failure scenarios.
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

Local CI helper checks: `python -B -m unittest discover -s .github/scripts -p 'test_*.py'`.
Workflow syntax: `actionlint .github/workflows/frontend.yml .github/workflows/measurements.yml`.

Local Windows cache-only measurements:
`go run -mod=readonly ./tools/dev/fairyc-windows-host-smoke --cache-measurements-only`.
This mode builds a standalone compiler, then reuses the process-cache, edit-invalidation,
persistent cold/warm, and bounded-growth measurement oracles. It writes four validated JSON
receipts to stdout with the same labels as the full measurement lane and removes its temporary
workspaces and compiler. Compiler construction is outside the recorded durations. It does not
run native or Atlas smokes, and neither workflow selects this mode automatically.

## Repository Shape

cli-tool and monorepo validation must stay focused on repository shape and must not imply generated application source code.
