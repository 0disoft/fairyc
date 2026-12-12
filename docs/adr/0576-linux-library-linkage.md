# ADR 0576 – Named Linux libraries and resource ownership diagnostics

Extend [ADR 0562](0562-linux-native-application-c-inputs.md) for the Go
CLI's Linux AMD64 application builds. The optional `libraries` array in
`fairy.linux.json` accepts up to 16 distinct names matching
`^[a-z][a-z0-9_]{0,63}$`. Keep the existing source requirement and
schema. Validate both at parse time and at the driver boundary. Append
each name as one `-lNAME` argument after the object response file in
declaration order, including on link recovery. Paths, raw flags, command
strings and linker search directories remain outside this manifest.

The declared manifest digest binds the library list in build receipts.
System libraries and their resolution are trusted host inputs outside
the Fairy source lock and local header verification. Application builds
always link; a failed link preserves the last published image. Removing
the list restores default host linkage.

The [SQLite example](../../examples/sqlite_resource/README.md) separates
the compile-time move check from execution evidence. CLI and editor
diagnostics for E1101 use the existing binding and move spans. No resource
layout crosses the public C ABI, and no SQLite API enters the SDK.
