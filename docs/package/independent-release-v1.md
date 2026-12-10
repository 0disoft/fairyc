# Publish and review one independent package

This workflow uses the Go Fairy C CLI, a local Git worktree, and a publisher
with an established Ed25519 signing key. Pass artifacts directly between
participants or use an HTTPS file host for the source ZIP. The catalog
signature and reviewed trust file establish publisher identity.

## Prepare a release from Git

Commit the package manifest and sources to a standalone package repository.
From the directory where the kit should be saved, run:

```sh
fairyc experimental registry-prepare-release "$package_repo" "$full_commit" build/release-kit.zip \
  --url https://packages.example/math-1.1.0.zip --sequence 2 --expires "$expiry_utc"
```

Choose a positive sequence and a future canonical UTC RFC 3339 expiry ending
in `Z`. Use the entire lowercase commit ID and a new ZIP path under `build/`.
The command reads the committed Git tree and applies the existing snapshot
limits. Identical committed bytes and catalog parameters produce the same kit.
The `fairyc.registry-release-kit/v1` receipt records the kit and catalog
SHA-256 hashes, source archive path and digest, and immutable Git snapshot.

Extract the kit into an empty directory. It contains three files:

| File | Use |
| --- | --- |
| `archives/<sha256>.zip` | Publish these exact bytes at the catalog URL or deliver them to the reviewer offline. Keep the digest filename for local caching. |
| `catalog.json` | The existing `fairyc.registry/v1` catalog containing the single package UID, version, URL and archive digest. |
| `catalog-signing.bin` | The exact Ed25519 signing message, including the existing domain prefix and NUL separator. |

Sign `catalog-signing.bin` with the publisher's Ed25519 signer. For an existing
OpenSSL Ed25519 key, the signing command and detached JSON conversion are:

```sh
openssl pkeyutl -sign -rawin -inkey "$publisher_key" -in catalog-signing.bin -out catalog.sig
python -c 'import json, pathlib; sig = pathlib.Path("catalog.sig").read_bytes(); assert len(sig) == 64; pathlib.Path("signature.json").write_text(json.dumps({"schema":"fairyc.registry-signature/v1","keyId":"publisher","signature":sig.hex()}), encoding="utf-8")'
```

Use the reviewed trust file's key ID in `signature.json`. Hand off the exact
`catalog.json`, `signature.json`, and source ZIP. Fairy C's publisher command
does not read keys, sign files, or upload artifacts. See the [trust file and
catalog contract](local-registry-preparation-v1.md#reviewed-trust-and-detached-signatures).

## Lock a first version

Configure the workspace's direct dependency and exact version in `fairy.toml`.
Resolve the signed catalog with a requests file that names the package UID,
exact version and destination path. The resolver validates the detached
signature, sequence floor and expiry before writing a proposal to stdout.

```sh
fairyc experimental registry-resolve trust.json catalog.json signature.json requests.json
```

Save the reviewed `sourcePlan` object as `fairy.sources.json`. Copy the source
ZIP into `build/package-sources/` using its `<sha256>.zip` name. Then run
`fairyc experimental fetch-packages --offline` and `fairyc check`. Preserve
the resulting lock for subsequent reviews and offline restoration.

## Review and transfer an update

In the locked baseline, put the proposed release ZIP into the source cache
alongside the baseline ZIP. Supply the newer signed catalog and an exact
request for the proposed version of the same direct dependency. The example
has one remote pin. If the source plan has other remote pins, the signed
catalog and requests must also resolve those pins unchanged. Export with
`--single` to check this one update and generate a portable review ZIP.

```sh
fairyc review-bundle export trust.json catalog.json signature.json requests.json build/review.zip --single
```

The export keeps the baseline in place. It records the changed binding,
candidate sources and lock, and the locked check. The inner review document
selects `fairyc.registry-update-single-review/v1`. The outer bundle and
receipt types follow the existing review transport. Without `--single`, export
requires a batch of two or more changes. `--verify-native` can be combined with
`--single` for the existing v3 native-input evidence.

Transfer the ZIP and its receipt's SHA-256 to a recipient with the same locked
baseline, installed baseline sources and its own reviewed trust file. The
recipient's archive cache can be empty. Replay verifies the signature again
and writes the approved candidate into a new directory under `build/`.

```sh
fairyc review-bundle replay trust.json incoming/review.zip "$review_sha256" --workspace build/reviewed
cd build/reviewed
fairyc fetch --locked --offline
fairyc build --locked
```

Verify that the reviewed and restored locks agree on the package's source
digest. To review changes in declared effects, run `fairyc experimental
atlas-effects --package-uid <consumer-uid>` in the baseline and candidate.
Compare `reachableEffects`, `effectSources`, and the analysis boundaries.
See the [effect review contract](../atlas/effect-review-v1.md).
