# ADR 0577 – Language 21 ownership and explicit locks

This decision governs the Go compiler's 1.0 surface. It supersedes earlier
automatic lock refresh rules. The experimental bootstrap candidate retains
its own command subset. The C ABI, runtime ABI 0 and manifest v1 stay fixed.

## Ownership

Use the existing attribute grammar. A public safe-borrow result with multiple
borrow or region inputs requires `@returns_borrow(input)` or
`@returns_borrow(Static)`. Inference checks the declaration and supplies
unambiguous results. List all contributing inputs in parameter order for separate return sites. Every individual return expression still requires a single origin.
The [v6 descriptor](../package/public-interface-hash-v6.md) carries this fact.

Each raw-pointer C declaration needs one mode per pointer or the declaration-wide
`@ffi_unchecked`. The escape remains unsafe and is visible in public identity.
A parameter may use `@ffi_borrow(x)`, `@ffi_retain(x)`, `@ffi_consume(x)`,
`@ffi_consume_success(x)`, `@ffi_out_owned(x)` or
`@ffi_out_owned_success(x)`. For a pointer result use `@ffi_owned(Result)`
or `@ffi_borrow(Result)`. Success modes require an i32 status and assume
zero means success. The verifier checks slot shape and agreement for a
shared link name. These declarations describe trusted C behavior.

A consuming call invalidates a named raw binding conservatively even for
conditional consumption. An owner may release a field directly in cleanup.
Owned outputs require a mutable pointer to a pointer. Immediately bind the
acquired pointer into a single-field resource whose cleanup calls a consumer
on the field. Use a null guard for nullable outputs. This rule covers error
returns as well as success. The [SQLite example](../../examples/sqlite_resource)
illustrates both open failure with an allocated handle and finalize failure
after consumption. The compiler checks adoption and a consuming site.
It cannot prove C implementations, arbitrary raw aliases, retention lifetimes,
successful release on every external error or conditional cleanup reachability.
Do not infer a retry protocol from a status annotation.

## Transition

Run `fairyc migrate --plan` on the 0.63 workspace. Correct ambiguous returns
and raw-pointer declarations manually. The tool never invents ownership.
`--check` exits 1 when edits remain and 0 when current. The plan and check
perform semantic validation without writing. `--apply` checks before
rewriting language 20 manifests and the root source lock. It writes a private
backup in `.fairyc-migration-v1.json` first and publishes files by individual
renames. Keep this file local. Avoid simultaneous writers.
`--rollback` preflights conflicts and restores those files, including after
an interrupted sequence. Native profiles added to the same source graph
may be discarded. Restore any manually edited sources from version control
and use the previous executable. SDK 2.0.0 is active. The 1.0.0, 1.0.0-rc.1
and 0.9.0 SDK bytes stay available for historical contract inspection.

## Source and native locks

`fairyc lock` writes `fairyc.lock/v2` from resolved sources and SDK. The
[v1 record order](../package/lockfile-v1.md) is retained with an optional
top-level `native` object. Source changes clear native profiles. Ordinary
checks and builds leave the lock alone and report `unlocked`.
`check --locked` verifies source and SDK without requiring a C compiler.

On Linux AMD64 GCC, run `fairyc lock --native` before locked build or run.
Repeat with `--release` or `--debug` as needed. The optional
`--verify-native` selects the staged local header closure for build.
Lock generation compiles and links without publishing or running the result.
Keys are `x86_64-linux-gnu/` plus development, release or debug. A separate
`-run` key binds runtime trap support for development and release.
Debug and verified-input locking prepare build only. Each value is a lowercase
SHA-256 over toolchain identity, profile, flags, generated C and runtime support, ordered libraries, native snapshot
and first-seen paths and bytes from GCC and GNU ld dependency reports.
Host paths enter the digest. The lock does not publish the paths themselves.
The toolchain, build host and stable files during compilation are trusted.
Dynamic loading after link remains outside the guarantee.

Stable locked build and run require matching evidence before publication or
execution. They bypass native object and executable caches. Unsupported
targets, toolchains and unrecognized reports fail closed. The build JSON
schema is `fairyc.workspace-build-receipt/v2` and `nativeSha256` records
the matched digest. The lock change does not extend native verification to
test, build-lib, experimental commands or the bootstrap compiler.
