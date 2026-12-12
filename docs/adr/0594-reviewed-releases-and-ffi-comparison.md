# ADR 0594 – Reviewed releases and FFI comparison

Fairy C v1.19 extends [reviewed builds](0586-reviewed-build-evidence.md)
and [ownership evidence](0592-ownership-path-evidence.md). The source
language, SDK, runtime and lock version stay unchanged.

## Reviewed builds

On Linux AMD64 GCC the stable replay command accepts `--release` directly
after `--workspace <destination> --build`. It selects the optimized profile
before lowering and linking. Development builds still produce a v2 receipt.
Optimized builds use [v3](../../spec/cli/stable-registry-review-build-v3.schema.json)
with a release-profile workspace v2 receipt. Each digest covers the exact
receipt bytes including the final newline. The approved source lock stays
independent of host settings. The build records its native dependency digest
and executable digest separately.

The review ZIP version controls native input coverage independently of the
build receipt version. A verified-local review includes declared project
headers and assets. A declared-only bundle does not gain that coverage by
selecting release. Verification and handoff packing accept historical v1
and v2 development receipts and reject profile/schema mismatches.
Offline verification needs a trusted receipt digest. It checks the
published bytes without rerunning GCC. The optimization choice and
toolchain identity remain producer claims. For older recipients replay
without `--release` to a new destination and communicate the new digest.

## C contracts

`ownership-diff BASE CANDIDATE --ffi --json` checks both workspaces and
projects reachable local packages, including private adapters. It identifies
C functions by package UID with features, module and link name. Signature
types come from the Linux AMD64 header probe. Parameter slots are zero-based.
Parent entries describe the source factory's parameter index. Cleanup
entries give the path status and sorted distinct C consumers of the field.
Build-local symbol IDs and source offsets are excluded from the comparison.
The report includes suggested caller actions for each changed field.

An optional `--module MODULE --header RELATIVE_FILE` before `--json`
requires the named root module to match its own header in each workspace.
Only that module is header-checked. Unsupported signatures, missing
modules and unverified sources fail the comparison. Neither a matching
signature nor an unchanged report proves runtime C behavior, raw alias
lifetimes or retention. Existing v1 and template v2 modes remain available.

The [SQLite index](../../examples/sqlite_index/README.md) exercises the
resource, traversal and export paths. A separate integration test places
its application sources in a signed registry update fixture. The example
alone has no registry dependencies or built-in signing credentials.
