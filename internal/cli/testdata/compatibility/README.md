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

`stage0.87-file-search.lock` preserves the lock from commit
`74f765e0890d5e2286bddcbc02b57915b04ed02b`. That revision has the same
manifest, sources, tests and sample as the frozen preview.6 workspace.
`TestRetainedSDKLockedWorkspaceCompatibility` uses that workspace with the
stage0.87, stage0.89, stage0.90 and SDK 0.1.0 through 0.8.0 locks to verify bundle
selection.

`stage0.89-file-search.lock` was generated for the frozen preview.6 workspace
by the Go compiler at `2992750dcf938d55ce6ebaf996ec9871d96a5f5b`.
`stage0.90-file-search.lock` was generated for the same workspace by the
compiler at `abde5783`. `stage0.90-vector` freezes the manifest, sources, tests
and lock for `examples/std_vec_quickstart` at that revision. Its native program
prints `42` in both build profiles and verifies the historical vector bundle.
`sdk-0.1.0-file-search.lock` was generated for the same file-search workspace
by the compiler at `0c436be5`.
`sdk-0.2.0-file-search.lock` was generated for that workspace by the compiler
at `10616123`.
`sdk-0.3.0-file-search.lock` and `sdk-0.3.0-vector.lock` were generated for the
frozen file-search and vector workspaces by the compiler at `695d47ef`.
`sdk-0.4.0-file-search.lock` and `sdk-0.4.0-vector.lock` were generated for those
same workspaces by the compiler at `a85fba3c`.
`sdk-0.5.0-file-search.lock` and `sdk-0.5.0-vector.lock` were generated for those
workspaces by the compiler at `e1f044b2`.
`sdk-0.6.0-file-search.lock` and `sdk-0.6.0-vector.lock` were generated for those
workspaces by the compiler at `aff58cce`.
`sdk-0.7.0-file-search.lock` and `sdk-0.7.0-vector.lock` were generated for those
workspaces by the compiler at `f1dbc1ba`.
`sdk-0.8.0-file-search.lock` and `sdk-0.8.0-vector.lock` were generated for those
workspaces by the compiler at `e70bd75d`. The same compiler generated
`sdk-0.8.0-json.lock` for the frozen JSON workspace and
`sdk-0.8.0-json-vector.lock` for that workspace with a second source importing
the vector module. The native tests run each pin in both build profiles.
`TestRetainedSDKLockedVectorWorkspaceCompatibility` checks the retained vector
locks using the same frozen vector sources and expected output.
`TestReleaseInstalledLockedWorkspace` checks, tests, builds, and runs the
file-search workspace with each historical SDK lock and verifies that the lock
is preserved.
