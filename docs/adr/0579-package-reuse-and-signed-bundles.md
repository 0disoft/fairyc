# ADR 0579 – Package reuse and signed bundles

Fairy C 1.2 keeps language 21, SDK 2.0.0, lock v2, the v2 build receipt
and public interface v6. These additions apply to the Go CLI.

## Incremental checks

`check --locked --cache` and the persistent path of `build --locked --cache`
still analyze all source. When only some ordinary packages hit, the compiler
derives current symbol identities from checked signatures, lowers the misses,
rebinds retained bodies and verifies the combined MIR. Public interface
changes invalidate downstream keys. Special contexts such as generics,
foreign declarations, nominal types, inline bodies, closures and state keep
their existing compilation paths. Failed partial assembly falls back to
source. A source edit requires an explicit lock refresh.

## Native development builds

For Linux AMD64 GCC, `build --locked --timings` can reuse a published
executable even with a declared C project. The build checks the native
profile, lock, workspace, C inputs, compiler, environment, dependency and
search directory signatures, output mode and image digest. A hit reports
`build.artifact=hit` with empty steps. A miss keeps the normal native lock
comparison before publication. The final cache is local and disposable.
Release, debug, explicit deadlines, verified-native mode, custom include
paths and unlocked C projects bypass this shortcut. GCC dependency reports
are required. Avoid hidden inputs and dynamic preprocessing in cached builds.

## Offline transfer

Use the same compiler executable, host target, source snapshot and lock.
For a release profile, append `--release` to lock, export and import.

```sh
fairyc lock --native
fairyc package-bundle export > packages.json
# Sign the exact bytes on the trusted producer with an existing Ed25519 key.
openssl pkeyutl -sign -rawin -inkey "$SIGNING_KEY" -in packages.json -out packages.sig
# Obtain the trusted raw public key (64 hex digits) independently.
fairyc package-bundle import packages.json packages.sig "$TRUSTED_PUBLIC_KEY_HEX"
fairyc check --locked --cache
fairyc build --locked --cache
```

Export builds ordinary packages from source in an empty private cache.
The canonical JSON line includes its final LF. The 32 MiB limit covers
the whole envelope and at most 256 records. Import verifies the raw 64-byte
signature before decoding. It checks compiler, target, profile, lock and
native digest, then requires full verified MIR reassembly against live
sources in an isolated cache. Native inputs are checked again by the actual
locked build. Only trust producers authorized to supply code. MIR verification
does not prove source equivalence. The bundle contains compiler-private
records and may expose implementation details.

Import writes verified records individually into `build/fairyc-check-cache-v1`.
An interrupted write can leave a verified subset. The profile gates transfer,
while the normal MIR cache remains independent of optimization level.
To recover, omit `--cache` or remove that disposable directory. A failed
import returns an error and never changes the lock. No network, registry,
private key handling or source-free linking is involved.

Coverage lives in `internal/workspacecompiler/partial_test.go`,
`internal/cli/check_cache_test.go`, `internal/cli/final_build_linux_amd64_test.go`
and `internal/cli/package_bundle_linux_amd64_test.go`.
