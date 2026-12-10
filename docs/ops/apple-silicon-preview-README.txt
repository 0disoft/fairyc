Fairy C Apple Silicon development preview

Verify the tar.gz and its SHA-256 sidecar before installing the two executables.
Keep the license files with fairyc and fairyc-lsp. Both executables accept
--release-version to show the candidate tag.

The native preview requires an Apple Silicon Mac running macOS 14 or newer
and Apple Clang 15 or newer with a macOS SDK from Xcode or its Command Line
Tools. Check with fairyc experimental doctor-target aarch64-apple-darwin.

Use --target aarch64-apple-darwin --cc clang with experimental build-workspace,
run-workspace and build-lib. The preview covers generated C11 without foreign
calls, and static C libraries with fixed-width integers and flat integer
records. See docs/abi/apple-silicon-preview.md for commands and physical-host
release checks.
