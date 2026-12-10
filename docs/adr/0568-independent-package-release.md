# ADR 0568 – Independent package release and review

- Accepted on 2026-12-11

The experimental `registry-prepare-release` command prepares one unsigned
catalog and a reproducible source archive from an immutable local Git commit.
The kit carries the exact signing input for an external Ed25519 signer. A
publisher can transfer its artifacts without a centralized registry service.

`review-bundle export --single` uses the existing offline review and replay
path for exactly one direct dependency version change. Its nested report
schema identifies single-update mode so replay can apply the same cardinality
checks. Existing batch reports and bundle schemas, detached signatures,
trust files, source plans and graph locks keep their formats.

The [publisher and consumer workflow](../package/independent-release-v1.md)
defines the kit and local approval, transfer and locked build steps. The
cross-host check exercises one package produced from Git, approved from its
verified catalog, exchanged with an empty archive cache, and restored by
each recipient before the native build.
