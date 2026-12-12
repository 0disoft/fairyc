# ADR 0575 – Incremental development builds

Extend [verified executable reuse](0574-linux-final-build-reuse.md) to
generated Linux AMD64 development partitions. Keep the 2 MiB single-unit
cutoff. Above it, split adjacent function groups by package and source,
then pack each group at function boundaries with a 512 KiB target. More
than 96 body groups fall back to normal packing. Debug, release and
application C use their existing layouts.

For non-inline programs each unit carries the exact prototypes for its
generated function references. This includes definitions, adapters, calls
and address references. The common header still owns types and runtime
declarations. Shared inline bodies retain all prototypes. For programs
without foreign functions or record types, use checked, distinct qualified
name hashes for private function symbols and number local identifiers
within a partition. Keep original names if two hashes collide.

The object driver reuses its bounded store and exact preprocessed snapshots.
The runtime has a separate key domain. Linux and Windows share the partition
limit, store policy and source/header digest encoding. Their compiler flags,
validation, key domains and tool invocations remain platform-specific.

For final reuse all bodies must pass the closed bootstrap include policy.
One body supplies the common header dependency report. The runtime and
linker provide independent reports. Missing evidence prevents recording the
image. Every changed build still links and checks the executable.

## Package cache

A missing package directory prevents a complete persistent MIR restore.
In this case perform normal lowering and whole-program verification, then
extract and publish only the definitely missing owner records. An existing
directory is a hint for suppressing writes. Only complete, verified reads
authorize MIR reuse. This policy applies to ordinary, generic and SDK
storage-transfer records with their existing verifiers. A subsequent
complete lookup can detect and repair corrupt entries.

For a single local package up to 128 KiB of source with no existing check
cache, an eligible development build can avoid creating that cache. A
source edit would change the only local package key, and an unchanged
build can reuse the executable. Existing check caches and multi-package
builds keep their persistent path.
