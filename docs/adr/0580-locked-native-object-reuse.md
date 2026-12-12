# ADR 0580 – Locked native object reuse

## Scope

The 1.4 Go CLI retains language 21, SDK 2.0.0, lock v2 and the native-v1
digest order. It adds a private object cache domain for eligible Linux AMD64
GCC builds. It does not change the CLI flags or receipt formats.

## Lock generation

`lock --native` lowers one resolved workspace and loads one set of application
inputs for both variants. Code emission still uses separate trap settings.
Build and run retain distinct link evidence and native digests. Debug and
verified-native profiles keep their existing single-variant policy.
The driver hashes the toolchain once per lock command, checks filesystem
identity before reusing it and rejects changes detected during compilation.
The CLI rechecks the workspace and declared native files before updating
the lock. Lock generation never publishes the application's executable.

## Reuse and validation

After a final image miss, eligible partitions run GCC preprocessing with
fresh dependency reports, including on object hits. The key binds the
compiler and subtools, target, profile, flags, environment, source, included
headers and preprocessed input. Only the exact preprocessed snapshot is
compiled on a cache miss. The runtime, generated C and application C can
hit independently. A broken object or failed cache operation falls back
to compilation. A link failure with reused objects permits one source retry.

The lock and image cache consume the same GNU report parser. The linker
still runs with a fresh dependency report. Its files and the header digests
are checked before publication. A matching object cannot authorize a new
lock or bypass a stale lock. The local object store is disposable and
requires a trusted user cache directory.

Source debugging, explicit deadlines, verified staging, unsupported GCC
environments and oversized partition sets retain the direct compilation
path. Volatile or unsupported preprocessing falls back per unit.
Custom include environments such as C_INCLUDE_PATH bypass this optimization.
Undeclared assembler or dynamic inputs remain outside the supported model.

## Observation

Use `build --locked --explain-cache` to inspect `objects.partition`,
`objects.runtime`, `objects.application` and `calls`. A first build after
locking can show image `no_record`, object hits, preprocessing and one link
with zero compilation calls. A later final image hit skips all tool steps.
Use the [edit benchmark](../benchmarks/build-edit-baseline.md) for elapsed
times. Compare lock and build totals, including any warm-up by the lock.

Regression coverage includes TestLockedPartitionReuse, TestFinalBuildReuse,
TestFinalBuildProjectHeader, TestExplainBuildCache and TestStableBuildTimingsStream
in internal/cli.
