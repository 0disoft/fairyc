# Locked workspace compatibility fixtures

`preview-6-file-search` preserves the manifest, lock, sources, tests and sample
input from `examples/file_search` at release commit
`740fa587075c1714bee5744090096bf511bb49c5` (`v0.1.0-preview.6`).
Its lock pins `fairyc-language/20` and SDK `0.0.0-stage0.88`.
The fixture is independent of future edits to the current example.
Keep its files byte-for-byte as released, including the existing lock.

`TestPreview6LockedWorkspaceCompatibility` copies the fixture to a temporary
workspace and expects `build --locked` in both profiles to produce an executable
that prints `lines=4 matches=2` for `sample.txt`.
