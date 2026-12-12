# ADR 0574 – Verified reuse of Linux development executables

The stable Go CLI can avoid lowering, emission, native commands and publication
when a previously published workspace executable still matches its inputs.
The workspace loader, parser and lock policy always run. The compiler only
records generated single-unit Linux AMD64 development builds using recognized
GCC installations with built-in specs, ordinary search settings and GNU
dependency reports. An unsupported driver, application C configuration,
debug or release profile, explicit native deadline or verified-native mode
keeps the existing build path. Other commands retain their own policies.

The bounded user store `fairyc/native-final-v1` holds at most 64 records and
4 MiB after collection. It stores dependency paths and fingerprints, toolchain
description and output digest. The only copy of the executable is the normal
workspace output. A workspace cannot provide its own receipt as evidence.
The cache assumes a trusted user cache and a stable local system toolchain
during each invocation, as with the existing runtime object cache.

Key inputs cover the workspace root, package and manifest digests, lock bytes,
SDK, profile, cache and lock modes, effective process environment, GCC path
and compiler file identities. The running Fairy compiler image and published
executable are verified by SHA-256. GCC reports headers from both translation
units. GNU ld reports startup objects, libraries and linker scripts. Track
tool and search paths, including missing include roots, using Linux device,
inode, mode, size and change time. Additionally hash the contents of .h
dependencies. Bound the number of paths and header bytes. A changed lock,
incomplete evidence, untrusted output path or mismatched fingerprint
requires a fresh build. The driver retries the ordinary invocation when a
linker cannot emit the report.

Only successful publication can populate the store. A hit leaves the existing
regular executable untouched and produces the same CLI success text or JSON
receipt. Removing the executable forces a rebuild. The release profile and
`run` remain independent of this cache.

See the [CLI contract](../cli/command-contract.md#stable-workspace-build-v1)
and [measurement procedure](../benchmarks/build-edit-baseline.md).
