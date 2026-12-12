# ADR 0586 – Offline reviewed builds and host evidence

The v1.11 Go CLI on Linux AMD64 GCC keeps source approval independent of
the machine that builds an application. A portable review export removes
host profiles from the baseline lock projection. Replay compares the same
projection, retaining exact matching for previously issued bundles.
The end-of-review check still uses the physical lock digest to detect edits.

## Build and transfer

```sh
fairyc review-bundle replay trust.json review.zip "$review_sha" --workspace build/approved --build
sha256sum build/approved/build/review-build.json
fairyc review-bundle verify-build review.zip "$receipt_sha" --workspace build/approved
fairyc review-bundle pack-build review.zip "$receipt_sha" build/handoff.zip --workspace build/approved
fairyc review-bundle verify-handoff build/handoff.zip "$receipt_sha"
```

The producer distributes the receipt digest through a trusted channel.
The recipient supplies that digest independently of the archive.
Review ZIP verification retains the registry signature, plan, package,
scope and native input checks. Only the private stage is compiled.
A failed compile must never publish a workspace.

The [v2 receipt](../../spec/cli/stable-registry-review-build-v2.schema.json)
uses three SHA-256 values in its nested build record.

| Field | Meaning |
| --- | --- |
| `lockSha256` | Approved candidate source lock including SDK and dependency graph |
| `nativeSha256` | GCC and linker evidence collected during the development build, including headers, libraries, flags and toolchain |
| `artifact.sha256` | Actual executable bytes |

Native identity can differ across machines. Offline verification checks the
receipt digest, reviewed source graph, declared or verified local inputs
and executable bytes. It does not reconstruct a remote system toolchain.
Keep the published workspace immutable. For another standalone build, prepare
a separate working copy with `fairyc prepare`.

## Historical inputs

The verifier accepts canonical v1 receipts, including the original nested
workspace receipt without native evidence. Only review operations may read
language 20 locks. Archived SDK bytes must match the pinned digest.
For replay of a historical source bundle, the compiler reconstructs the old
graph and checks a migration view with the current SDK. The historical MIR
function count remains archived metadata. Package and source counts must
match. Native compilation and effect review require explicit migration first.

Replay to a directory without `--build`, copy it, then run
`fairyc migrate --plan`, `fairyc migrate --apply` and `fairyc prepare`
in the copy. Retain the original review and receipt. To roll back, restore
the manifests and lock with `fairyc migrate --rollback` in the copy.
