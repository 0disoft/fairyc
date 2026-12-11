# Generated lockfile v1

- Status: Executable prototype contract
- Decision: `docs/adr/0145-generated-lockfile-v1.md`
- File: `fairy.lock`
- Schema: `fairyc.lock/v1`
- Implementation: `internal/lockfile/`

`fairy.lock` is generated canonical JSON, not a second human manifest. It contains only the
root-reachable resolved graph. Package records are sorted by full PackageInstanceId; dependency
records are sorted by owner ID, binding, and target ID. Empty feature and dependency collections
are JSON arrays, never `null`.

Each package record retains the complete tuple needed to recompute PackageInstanceId v1 and a full
package-source digest. A local record uses `sourceKind: "local"`, uses that digest as source
identity, and stores `localPath` as `.` or the canonical workspace-relative member path. An SDK
record uses `sourceKind: "sdk"`, has an empty `localPath`, and records exact `sdkIdentity` and
`runtimeAbi`; its source identity composes those values with the digest. Absolute paths, timestamps,
environment values, internal node handles, compiler cache paths, and credentials are forbidden.

Strict reading recomputes identities and rejects unknown/duplicate fields, malformed or
contradictory IDs, unknown edge endpoints, duplicate bindings, noncanonical ordering, and cycles.
`MatchesWorkspace` compares a parsed document to a newly validated workspace and reports any drift
as stale. `WriteAtomic` writes only canonical validated bytes through a flushed same-directory
temporary file and rename.

`Read` accepts only a regular file of at most 8 MiB. Inspection captures a stable file identity
through an opened parent root, including on Windows where plain path metadata can defer identity
lookup. The default opener uses the shared rooted regular-file admission, and the reader compares
the opened handle's identity, kind and size against the inspection before reading content. A
replacement regular file, final symlink, special file or oversized opened file is rejected. Reads
remain capped at the byte limit plus one probe byte if the same file grows after admission.

The existing `Read(path)` signature and parse-error raw-byte result remain unchanged. The internal
Go `ReadWithOptions` entry optionally accepts a caller context and per-call inspection/open
operations; nil fields retain Background and the host operations. An injected inspection must
capture file identity at inspection time, as `os.Root.Lstat` does. The reader owns and closes
each returned file. I/O, close and cancellation failures retain their causes and return neither
a successful document nor raw bytes. Cancellation is checked between bounded reads, including
final EOF and close; synchronous filesystem calls themselves are not preempted. Consecutive
zero-byte successful reads fail with `io.ErrNoProgress` at 100 attempts.

Handle identity does not make an in-place concurrent rewrite an atomic content snapshot;
`MatchesWorkspace` still owns comparison with the newly validated workspace.

The library does not decide whether a CLI invocation may refresh a missing or stale lock.
An SDK record carries an exact version and source digest. Lock parsing validates
the record and its identity. On `--locked` paths the CLI reads the lock once,
selects the named bundled SDK before package resolution, verifies its source
digest, and compares the complete resolved graph with the same lock document.
An unavailable version or different source digest fails without a fallback.

The Go compiler bundles SDK `1.0.0` as its default and retains SDKs `0.1.0`
through `0.9.0`, `1.0.0-rc.1` plus
`0.0.0-stage0.87`, `0.0.0-stage0.88`, `0.0.0-stage0.89` and `0.0.0-stage0.90` for
`fairyc-language/20` and `fairyc-runtime/0`.
The SDK version advances independently of the compiler release version.
SDK `0.2.0` adds compiler-side discovery. It ships the same source bytes as
SDK `0.1.0` and `0.0.0-stage0.90`. They have equal source digests for the same
bundle, and distinct package instance identities because the SDK version also
participates in that identity.
SDK `0.3.0` adds the fixed-buffer `std::num::format_i64_decimal` formatter and
changes both source digests. SDK `0.4.0` adds `std::text::validate_utf8_detailed`
and changes both digests again. SDK `0.5.0` adds the buffered `std::fs` record
reader. SDK `0.6.0` adds UTF-8 file removal and portable error classification.
SDK `0.7.0` adds allocation-free insertion to `std::vec`. Its core digest is
identical to SDK `0.6.0`. Its vector bundle has a new digest, and both bundles
have new package instance identities because the SDK version changed.
SDK `0.8.0` adds optional `std::json`. It preserves the `0.7.0` source
digests for core and core plus `std::vec`. Core plus `std::json` and core
plus both optional modules each have a distinct source digest.
SDK `0.9.0` adds `std::fs::save_file_utf8` in the core. This changes the
source digest for each import combination. All four SDK `0.8.0` combinations
remain bundled with their original digests.
SDK `1.0.0` and the retained `1.0.0-rc.1` use the exact four `0.9.0` source
digests with distinct version identities. See the
[SDK migration guide](../runtime/sdk-1.0-candidate.md).
Locked workspaces keep their pinned SDK bytes.
Production imports determine which bundle must match the lock digest.
Test-only imports may add optional modules available in the same SDK version
without changing the production lock. SDK selection uses only compiler-bundled
sources. Commands without `--locked` continue to use the default SDK.

The unstable `experimental check-workspace` supplied the first narrow policy: ordinary mode
refreshes after a valid graph exists; `--locked` requires an exact match and never writes. ADR 0175
adopts exactly that policy for stable `fairyc check [--locked]`; ADR 0176 and ADR 0177 apply it
unchanged to stable `fairyc build [--release] [--locked]` and `fairyc run [--release] [--locked]`.
ADR 0148's experimental `build-workspace` and
`run-workspace` reuse the same lock behavior before package-aware Windows compilation.

## Coordinating lock writers

The Go CLI serializes the final comparison and atomic replacement for SDK
pinning and ordinary lock refresh. Pinning compares the SHA-256 of the current
lock with the verified input while holding the writer lock. A stale pin or
busy writer fails without replacing the file. Review the winning lock and
retry. An unlocked refresh still selects the default SDK.

Linux uses a nonblocking advisory lock on the workspace directory. Closing
the descriptor releases it even after process termination. Other hosts use
an exclusive `.fairy-lock-writer` directory. After interruption, remove that
empty directory only after confirming no writer remains. Independent tools
that ignore this protocol can still edit the file. Locked readers never
acquire a writer lock.
