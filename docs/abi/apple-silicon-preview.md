# Apple Silicon native preview

Fairy C v0.49 introduces the opt-in aarch64-apple-darwin target. It requires
native arm64 macOS 14 or newer, Apple Clang 15 or newer, and a macOS SDK
selected by xcrun. The target uses the
[Apple ARM64 ABI](https://developer.apple.com/documentation/xcode/writing-arm64-code-for-apple-platforms).
Clang owns Apple calling conventions and object generation. Fairy C describes
the LP64 layout and checks thin ARM64 Mach-O artifacts and static archive symbols.

Preview coverage includes the compiler and language server, generated C11
executables without foreign calls, and fixed-width integer exports and flat
integer @repr(C) records up to 16 bytes in static C11 libraries. There is no
preview support for SDK modules that require native foreign calls, external
C inputs, C++23, CMake packages, shared libraries, or Intel Macs. Windows and
Linux keep their existing defaults. The Apple target requires explicit flags
and uses the existing fairy.lock format.

## Build and consume

Start from a workspace with a native-free i32 main. For the library example
below, also define an integer function named main::scalar.

~~~sh
fairyc experimental target-spec aarch64-apple-darwin
fairyc experimental doctor-target aarch64-apple-darwin
fairyc check
fairyc check --locked
fairyc experimental build-workspace --target aarch64-apple-darwin --cc clang \
  --profile low --locked --json --output build/program
fairyc experimental run-workspace --target aarch64-apple-darwin --cc clang \
  --profile low --locked
fairyc experimental build-lib --target aarch64-apple-darwin --cc clang \
  --locked --output build/exports.zip --export main::scalar=fairy_scalar
fairyc verify-library build/exports.zip
~~~

Add --abi-records to export flat records. The ZIP holds the header, static
archive, ABI report and verification receipt. A C consumer includes
fairyc_exports.h and links libfairyc_exports.a using Apple Clang.

## Check a candidate archive

Run from a clean source checkout on macOS or Linux, including WSL, with Go,
Node.js and tar. Packaging
cross-builds both Go executables, verifies their revision, includes license
files, and checks executable modes and each payload hash. It prints local paths
and the archive digest.

~~~sh
node tools/apple-silicon-preview/candidate.mjs pack --version v0.49.0
node tools/apple-silicon-preview/candidate.mjs verify \
  --archive <archive-path> --checksum <sidecar-path>
~~~

On a physical Apple Silicon Mac, transfer both files and run the installed
smoke using the same source revision. The check writes fresh executable
copies from the checked archive, verifies the release stamp, initializes
and shuts down LSP, builds and runs a locked CLI in both profiles, and links
and runs a C consumer of the exported integer and flat record. It also checks
that traps stay distinct from ordinary exit codes. Retain the
JSON output with the archive. Its revision and SHA-256 identify the exact
bytes tested.

~~~sh
node tools/apple-silicon-preview/candidate.mjs smoke --version v0.49.0 \
  --archive <archive-path> --checksum <sidecar-path>
~~~

Cross-build and checksum results alone do not qualify the preview for
publication. Record the physical smoke first. The Apple Silicon preview has
its own archive and does not change the Windows/Linux release record.
