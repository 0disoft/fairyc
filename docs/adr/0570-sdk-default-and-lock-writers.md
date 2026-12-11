# ADR 0570 – SDK 1.0 default and lock writers

Fairy C v0.56.0 selects SDK `1.0.0` for new and unlocked workspaces.
Retain the [candidate](0569-sdk-1.0-compatibility-candidate.md) and baseline
as distinct pins sharing the same frozen sources. The contract fingerprint
covers all four optional module combinations. A future source change must
retain these bytes for all three version identities.

Atomic rename alone permits another writer to replace the verified lock
between comparison and publication. Use one [writer protocol](../package/lockfile-v1.md#coordinating-lock-writers)
for ordinary updates and SDK migration. Keep semantic checks outside the
critical section and compare the verified digest again under the lock.
Neither the lock schema nor the runtime ABI changes.
