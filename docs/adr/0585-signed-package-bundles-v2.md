# ADR 0585 – Signed package bundles, trust scopes and build evidence

Fairy C 1.9 keeps [the v1 transfer](0579-package-reuse-and-signed-bundles.md),
language 21, SDK 2.0.0, public interface v6, lock v2 and the workspace build
receipt v2. The optional Go CLI v2 flow runs on Linux AMD64 GNU. Both sides
need the same compiler executable, profile, ABI, language, SDK instance,
runtime, cache family and root package coordinate. Both need local sources
and a current native lock. Package source edits may change the lock digest.

## Example for examples/file_search

On a trusted producer, use an existing Ed25519 signing key. Keep it outside
the workspace. Sign the exact exported bytes, including the final LF.

```sh
fairyc lock --native
fairyc package-bundle export --v2 > packages.json
openssl pkeyutl -sign -rawin -inkey "$SIGNING_KEY" -in packages.json -out packages.json.sig
```

Copy the JSON and detached 64-byte signature. The consumer obtains the
[trust policy](../../spec/cli/package-bundle-trust-v1.schema.json)
independently. Replace the placeholder with the 32-byte raw Ed25519 public
key encoded in 64 lowercase hex digits.

```json
{
  "schema": "fairyc.package-bundle-trust/v1",
  "keys": [{
    "id": "team",
    "publicKey": "<trusted public key>",
    "revoked": false,
    "packages": ["example.file-search", "fairyc.std"]
  }]
}
```

Use a policy of up to 16 KiB with one to eight unique keys and IDs. Each
signer must cover every package UID in the signed graph, including SDK and
source-only entries. There are no wildcards or combined permissions.
To rotate, distribute a second key under a distinct ID, switch signing,
then mark the old key revoked or remove it. Revocation affects subsequent
checks. Previously imported records remain in the disposable cache.
Remove that cache when withdrawing trust and rebuild from trusted inputs.

In the consumer workspace, refresh the native lock after local edits.
Append `--release` to the lock, export and consumer commands for release.

```sh
fairyc package-bundle verify packages.json --trust trust.json
fairyc package-bundle import packages.json --trust trust.json --dry-run
fairyc package-bundle import packages.json --trust trust.json
fairyc package-bundle build packages.json --trust trust.json > evidence.json
```

## Admission and recovery

Signature verification precedes bundle decoding. The v2 JSON line contains
the producer identity and lock hashes, root coordinate, plan and ordered
compiler-private whole-package records. The plan records dependency edges,
source digests, public interface hashes, published FFI and borrow contracts,
generic interfaces and specialization IDs. A package with no executable
body contributes only its interface. A body too large for the cache can
be marked `source_only`. At least one transferable record is required on
export. The envelope limit is 32 MiB and the graph limit is 256 packages.

Current source analysis computes all keys and selects the disk namespace.
Only a matching coordinate, key and metadata can seed the private staging
cache. Incompatible packages are lowered from current sources. Changed
specialization sets invalidate that package as a unit for transfer.
[Local specialization reuse](0584-generic-reuse-and-contract-review.md)
remains available for ordinary cached development builds. Rejected matching
records or failed combined MIR verification abort the operation. Unsupported
state, inline, closure and aggregate cases retain their source build path
outside v2.

Verify and dry-run discard their staging directory. Import publishes the
verified cacheable records, including local replacements, one at a time.
An interrupted publication may leave a verified subset. No command edits
the lock. Build skips workspace MIR and final-image lookups, compiles the
staged result, enforces the current native lock and publishes the executable.
It can run independently of import. Its report includes the actual receipt,
tool work and the provenance of each package in this invocation.

Only authorize producers trusted to supply executable code. A signature
authenticates bytes. MIR verification does not prove source equivalence.
The local JSON report is unsigned. The policy has no automatic expiry or
online revocation service. Use the CLI output contract for report fields.
