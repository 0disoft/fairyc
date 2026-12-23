# Release

## Published Linux and Windows AMD64 release

**[v4.38.0 release scope](v4.38.0-notes.md)** covers the compiler and LSP only. Independent operator verification is incomplete. The broader v4 support review remains on hold.

<a id="published-linux-and-windows-amd64-preview"></a>
<!-- published-release:start -->
[v4.38.0](https://github.com/0disoft/fairyc/releases/tag/v4.38.0) contains the unsigned
Go Stage 0 compiler and language server for Linux GNU AMD64 and Windows AMD64,
built from `9727260478b8cf284b676163b4e285edc2f6a7b2`.

- Linux GNU AMD64 · [tar.gz](https://github.com/0disoft/fairyc/releases/download/v4.38.0/fairyc-linux-amd64-candidate.tar.gz) · [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v4.38.0/fairyc-linux-amd64-candidate.tar.gz.sha256)
  Archive SHA-256 `13f28df72f067171a5453d31d53d39b5bebb58e18aec413629a09eb635dba9bd`.
- Windows AMD64 · [ZIP](https://github.com/0disoft/fairyc/releases/download/v4.38.0/fairyc-windows-amd64-preview-candidate.zip) · [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v4.38.0/fairyc-windows-amd64-preview-candidate.zip.sha256)
  Archive SHA-256 `04edd5e04f7283e7de78c793ed3848e550e6b22188f60792754579cc3248809d`.

Follow the [installation smoke guide](#local-installation-smoke) and confirm
`fairyc --release-version` and `fairyc-lsp --release-version` both report `v4.38.0`.
<!-- published-release:end -->

For an existing `fairyc-language/20` project, keep its `fairy.lock` and run
`fairyc check --locked` and `fairyc build --locked` from its workspace.
The linked GitHub release includes the release notes and exact-revision CI.

### Historical v0.2.0 AMD64 release

[v0.2.0](https://github.com/0disoft/fairyc/releases/tag/v0.2.0) contains the
unsigned Go Stage 0 compiler and language server for Linux GNU AMD64 and
Windows AMD64. Both packages were built with Go 1.27.1 from
`7e1d43e1b1af9c3d7ac60e65a3e54453fc2678ab`.

- Linux GNU AMD64 · [tar.gz](https://github.com/0disoft/fairyc/releases/download/v0.2.0/fairyc-linux-amd64-candidate.tar.gz) · [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v0.2.0/fairyc-linux-amd64-candidate.tar.gz.sha256)
  Archive SHA-256 `469a959a8fe6d95eade9081f184fb781c0f5d0ea75b4326a93b76d367eeba7e9`.
- Windows AMD64 · [ZIP](https://github.com/0disoft/fairyc/releases/download/v0.2.0/fairyc-windows-amd64-preview-candidate.zip) · [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v0.2.0/fairyc-windows-amd64-preview-candidate.zip.sha256)
  Archive SHA-256 `bc54389c6c0f3d7e476bde03603e035c7d42be0d0aa11ce02830b94eb8f12bb8`.

Anonymous downloads matched both approved archives and sidecars. Each package
passed all seven internal file checks, and the Windows and WSL installation
smoke runs passed all 14 steps each. Both executables reported `v0.2.0` via
`--release-version`. The exact-source CI run passed 20 jobs and skipped the
published-ZIP-only job. [CI results](https://github.com/0disoft/fairyc/actions/runs/47574522521)

## Published Linux and Windows AMD64 preview

[v0.2.0-preview.1](https://github.com/0disoft/fairyc/releases/tag/v0.2.0-preview.1)
contains the unsigned Go Stage 0 compiler and language server for Linux GNU
AMD64 and Windows AMD64. Both packages were built with Go 1.27.1 from
`489190b83661d1185d25f8195bfdb6a75f02823f`.

- Linux GNU AMD64 · [tar.gz](https://github.com/0disoft/fairyc/releases/download/v0.2.0-preview.1/fairyc-linux-amd64-candidate.tar.gz) · [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v0.2.0-preview.1/fairyc-linux-amd64-candidate.tar.gz.sha256)
  Archive SHA-256 `506cd0ab7201fed2c608e63ed9f0628f4fbe7950bec70146cb176409183d74c9`.
- Windows AMD64 · [ZIP](https://github.com/0disoft/fairyc/releases/download/v0.2.0-preview.1/fairyc-windows-amd64-preview-candidate.zip) · [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v0.2.0-preview.1/fairyc-windows-amd64-preview-candidate.zip.sha256)
  Archive SHA-256 `690532151a9f193366d5986a88823851eb02c98ec87f5fb0d54fdf7452e3931a`.

Anonymous downloads matched both approved archives and sidecars. The seven file
hashes in each package matched, and both the Windows and WSL installation smoke
runs passed all 14 steps. The exact-source CI run passed 20 jobs and skipped
the published-ZIP-only job. [CI results](https://github.com/0disoft/fairyc/actions/runs/47546630199)

## Published Windows AMD64 release

[v0.1.0](https://github.com/0disoft/fairyc/releases/tag/v0.1.0) contains the unsigned
Go Stage 0 compiler and language server for Windows AMD64 with SDK `0.0.0-stage0.88`.
Download the [ZIP](https://github.com/0disoft/fairyc/releases/download/v0.1.0/fairyc-windows-amd64-preview-candidate.zip)
and its [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v0.1.0/fairyc-windows-amd64-preview-candidate.zip.sha256).

- Source revision `e5b2ccad7495f0fefd9c3e61981fc38a413bd45d`, built with Go 1.27.1.
- The 11,032,398-byte ZIP has SHA-256 `f0c41f196a4336c674a591369486fb94dc05699992efd3ed571cfe33b213bbc6`.
- All 16 packaging smoke steps passed. On the Windows build host, anonymous downloads matched the approved ZIP and sidecar, all seven internal file hashes matched, and the extracted compiler passed all 14 installation smoke steps.
- Exact-revision CI had 20 passed jobs, including Windows native smoke and Linux C differential, and one skipped published-ZIP job. [CI results](https://github.com/0disoft/fairyc/actions/runs/47537788382)

### Published Windows AMD64 preview

[v0.1.0-preview.6](https://github.com/0disoft/fairyc/releases/tag/v0.1.0-preview.6) was published as an experimental prerelease.
It contains the unsigned Go Stage 0 compiler and language server for Windows AMD64 with SDK `0.0.0-stage0.88`.
Download the [ZIP](https://github.com/0disoft/fairyc/releases/download/v0.1.0-preview.6/fairyc-windows-amd64-preview-candidate.zip)
and its [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v0.1.0-preview.6/fairyc-windows-amd64-preview-candidate.zip.sha256).

- Source revision `740fa587075c1714bee5744090096bf511bb49c5`, built with Go 1.27.1.
- The 11,015,044-byte ZIP has SHA-256 `6103479db410db738c799ba093bdf2e554b3a2be27525000f7bc47996d686b05`.
- All 16 packaging smoke steps passed. The ZIP, sidecar, and all seven files listed in `SHA256SUMS.txt` passed hash verification.
- Exact-revision CI had 20 passed jobs and one skipped optional published-ZIP job. Windows native smoke and Linux C differential both passed. [CI results](https://github.com/0disoft/fairyc/actions/runs/47341454178)
- On the Windows build host, an anonymous download matched the retained ZIP and its seven internal file hashes. All 15 public package process checks passed.

### Historical preview.4 publication

[v0.1.0-preview.4](https://github.com/0disoft/fairyc/releases/tag/v0.1.0-preview.4) was published for Windows AMD64.
It contains the unsigned Go Stage 0 compiler and language server for Windows AMD64.
Download the [ZIP](https://github.com/0disoft/fairyc/releases/download/v0.1.0-preview.4/fairyc-windows-amd64-preview-candidate.zip)
and its [SHA-256 sidecar](https://github.com/0disoft/fairyc/releases/download/v0.1.0-preview.4/fairyc-windows-amd64-preview-candidate.zip.sha256).

- Source revision `d08fe22b21fb6eb8481915c34abb463a9aa69cb3`, built with Go 1.27.1.
- The 11,001,080-byte ZIP has SHA-256 `d71ac2491e8059b54fe382613827d74046cb79e9f0f361364b6c29dcc454b930`.
- All 16 packaging smoke steps passed. The extracted executables passed LSP initialization and shutdown, starter checks, and native tests and runs in development and release modes. The ZIP, sidecar and all seven files listed in `SHA256SUMS.txt` passed hash verification.
- The exact-revision workflow finished with 21 jobs passed and one skipped. Windows native smoke and Linux C differential both passed. [CI results](https://github.com/0disoft/fairyc/actions/runs/46048224274)
- After publication, anonymous downloads of both assets returned HTTP 200. The downloaded ZIP matched the approved size and hash, all seven internal file hashes matched, and a fresh starter passed all eight steps on the Windows build host.

### Preview.4 verification on GRAM13 (2026-11-28)

GRAM13 (Windows AMD64, PowerShell 5.1.26100.9711) downloaded the published ZIP
and sidecar. The ZIP and all seven listed file hashes matched. The
`results.json` receipt recorded host `GRAM13`, acquisition `public-download`,
and all 15 process checks passed with exit code 0 and no skips. The checks
covered compiler and LSP versions, LSP initialization and shutdown, starter
checks and semantic testing, and native tests, builds, direct executable
runs, and `fairyc run` in both development and release profiles.
See the [public ZIP verification guide](windows-preview4-gram13.ko.md).

Report vulnerabilities through [GitHub private reporting](https://github.com/0disoft/fairyc/security/advisories/new).

### Historical preview.2 verification on GRAM13

The public preview.2 ZIP passed all 15 verifier process checks on GRAM13 with
Windows PowerShell 5.1, including direct execution of both newly built native
profiles. The ZIP and all seven listed file hashes matched.
See the [preview.2 verification guide](windows-preview2-gram13.ko.md).

## Historical local preparation (2026-11-04)

The [frontend regression and Windows ZIP recheck](windows-preview-readiness-20261104.md)
records local execution of the earlier `9bc77723` candidate outside the checkout.

## Windows editor preview draft (2026-10-28)

Local-only Korean draft: [windows-editor-preview-release-draft.ko.md](windows-editor-preview-release-draft.ko.md).
Exact file identities: [windows-editor-preview-assets.json](windows-editor-preview-assets.json).
The draft does not change the published status or release gates below.

## Operational Contract

Starting with v2.96.0, Linux and Windows packaging and installed smoke receipts
carry `file_set: fairyc.release-files/v2`. The shared list in
`tools/release-files.mjs` covers the compiler, language server, README and six
license or notice files including `NOTICE` and `LICENSE-LLVM-EXCEPTION`.
Verify all nine entries plus the separate checksum manifest. If any entry is
missing, rebuild from the corrected source before publishing. Historical
receipts without the identifier retain their original file list.

New Windows/AMD64 preview candidates are experimental compiler and
language-server ZIPs for Windows/AMD64 developers. They contain the Go Stage 0
compiler, `fairyc-lsp.exe`, and their notices, not the Fairy-written parser
candidate. Both executables share the same clean source revision, Go toolchain
and `-trimpath -ldflags="-s -w"` flags. The VS Code VSIX remains a separate
package and is not in the ZIP. Checking and semantic tests need no C toolchain;
native tests and execution require a local x64 MSVC toolchain and Windows SDK.
Linux target promotion, self-hosting and C-relative performance budgets are
separate work.

Linux GNU AMD64 compilers implement ordinary `build/run/test --native` with
GCC or Clang and the production SDK. Linux C differential passed at the
`v0.2.0` source revision. The [published release](#published-linux-and-windows-amd64-release)
offers a prebuilt Linux archive. Target maturity follows the existing contract.
See [ADR 0426](../adr/0426-linux-native-workspace-tests.md) for the Linux workspace scope.

Build both archives from the same clean `main` commit with the intended release
tag and the Go version listed in the distribution notices. Run the first command
on Windows and the second on the reference Linux system:

```text
node tools/starter-smoke.mjs --package-local --release-version <tag>
node tools/linux-release/pack.mjs --release-version <tag>
```

The compiler and language server must both report the intended tag through
`--release-version`. Record the source revision, archive SHA-256, executable
hashes, Go toolchain, and packaging receipts. Keep each verified archive with
its `.sha256` sidecar. Run the [release candidate checks](../../VALIDATION.md#local-release-candidate-checks)
on freshly extracted binaries before approving the exact bytes for publication.
An untagged local candidate can omit `--release-version`.

Run `node tools/release-preflight.mjs` before packaging to check the shared
CLI help and argument contract locally. The installed-candidate check also
runs this preflight.

For a stamped AMD64 candidate, the local validation command takes the fresh
extraction directory, expected release tag, full source commit and an extracted
`v0.39.0` baseline for the same host. Use the published
[Linux tar.gz](https://github.com/0disoft/fairyc/releases/download/v0.39.0/fairyc-linux-amd64-candidate.tar.gz)
or [Windows ZIP](https://github.com/0disoft/fairyc/releases/download/v0.39.0/fairyc-windows-amd64-preview-candidate.zip)
and verify its accompanying SHA-256 sidecar before extraction. The smoke runner
checks the baseline compiler against the pinned published executable hash before
using it. To check an older upgrade path, supply the extracted v0.31.0
directory instead. The runner identifies the version by the compiler SHA-256.
Keep the baseline, packaging receipts and archives in place.

```text
node tools/release-candidate-smoke.mjs --installed <absolute-extracted-directory> --release-version <tag> --revision <full-commit> --upgrade-baseline <absolute-v0.39.0-directory>
```

Pass `--package-receipt <receipt.json>` after the revision to check that the
archive and sidecar next to the packaging receipt match the extracted install
under test. Keep the resulting smoke receipts for Linux AMD64 and Windows AMD64.
For Linux AMD64 GCC, the language 21 upgrade gate checks historical workspaces
on a copy with `migrate --plan`, `migrate --apply` and `prepare --all`.
It compares application output, verifies the original lock after rollback,
links the original C header and consumer against the candidate library,
and verifies the prior compiler's library bundle. The separate signed review
replay check still requires the original build receipt. A successful source
migration does not certify compatibility with archived review evidence.

### Save and reuse an AMD64 platform check

The manual `windows-release.yml` workflow accepts a stable `version` on the
selected branch. It builds the Windows ZIP with Go 1.27.1, checks a fresh
installation against v0.39.0, and uploads the ZIP, sidecar and `windows.json`
as the `windows-amd64` artifact. It has read-only repository access. Combine
that record with Linux evidence from the same revision before publication.

On Ubuntu AMD64, use the smoke receipt produced with `--package-receipt`.
Keep the archive and sidecar beside the package receipt and the compiler
identity log beside the smoke receipt when creating the record.

```sh
node tools/release-candidate-record.mjs --platform <linux-package-receipt> <linux-smoke-receipt> linux.json
node tools/release-candidate-record.mjs --verify-platform linux.json <linux-archive-directory>
```

The `fairyc.release-platform/v1` file includes the original packaging and
smoke receipts and compiler identity log. Transfer it with its archive and
sidecar. Generate windows.json the same way on Windows AMD64. To reuse both
checks, place both archives and sidecars in one directory and run:

```sh
node tools/release-candidate-record.mjs --combine linux.json windows.json <archive-directory> candidate.json
```

This rechecks the archived bytes, inputs and platform identities. Both records
must match on release version, revision, SDK, Go version and upgrade baseline
version. Use fresh output paths. A platform record covers one host only.

### Combined AMD64 candidate

Combine the two packaging receipts and the two installed smoke receipts before
dispatching the exact-candidate CI:

```text
node tools/release-candidate-record.mjs --create <linux-package-receipt> <linux-smoke-receipt> <windows-package-receipt> <windows-smoke-receipt> <candidate.json>
node tools/release-candidate-record.mjs --verify <candidate.json> <archive-directory>
```

Keep the archives and sidecars next to their packaging receipts for `--create`.
Keep each `compiler-identity.log` next to its installed smoke receipt. The
`fairyc.release-candidate/v2` record binds both archives to one release tag,
source commit, SDK identity and Go version. It records the installed file
hashes, completed checks, input evidence hashes and each platform's pinned
upgrade baseline. Historical v1 records remain readable with their original
set of checks.
Stage both archives and sidecars in one directory for `--verify`, which rechecks
their names, sizes and hashes against the retained record. Use the record's
commit for the separate [full Frontend check](#exact-candidate-dispatch).

The [Linux ARM64 preview](../abi/linux-arm64-preview.md#preview-archive-and-physical-installation-check)
uses explicit packaging and a physical installation check with its own receipt.
The [Apple Silicon preview](../abi/apple-silicon-preview.md#check-a-candidate-archive)
uses its own macOS ARM64 archive and physical installation check.

After publication and independent verification of the public bytes, update the
current download metadata, the six READMEs, and this guide together:

```text
node tools/release-downloads.mjs --from-smoke <linux-smoke-receipt> <windows-smoke-receipt>
node tools/release-downloads.mjs --verify-assets <download-directory>
```

The release preflight checks all download sections against
`docs/ops/published-release.json` without a network request. Update them with
`node tools/release-downloads.mjs --write`. The translated sections keep their
wording and receive the current release tag and download guide link.

For a combined local check, download both current AMD64 archives and their
SHA-256 sidecars into one directory, then run
`node tools/release-preflight.mjs --verify-assets <download-directory>`. It
checks the documentation, verifies both archive hashes against the published
metadata and sidecars, and runs the CLI preflight. After verification, use the
[local installation smoke](#local-installation-smoke) on each platform.

Both packers use `-trimpath` and the `-s -w` linker flags for the Go executables.
It preserves version metadata and Go stack traces but omits native compiler debugging data.
Ordinary development builds keep that data. The receipt records build flags and executable/ZIP
bytes. At `3679d2a3` with Go 1.27.1, the compiler shrank from 17,849,344 to 13,094,400 bytes
(26.6%); these are executable sizes, not ZIP sizes or native-program size changes.

### Recheck a retained candidate

Before transfer or publication, recheck the exact retained candidate without rebuilding:

```text
node tools/windows-preview/verify.mjs --receipt <.cache/starter-smoke-.../receipt.json> --revision <full-approved-source-commit>
```

The command requires all sixteen successful starter steps plus both release
version probes for a stamped package (eighteen in total), clean
Windows/AMD64 build identity, release build flags, the receipt-owned ZIP and its
checksum sidecar, the exact extracted file set, and compiler, language-server
and license-file hashes. A v2 receipt records both executable hashes and sizes.
The verifier still accepts historical v1 receipts with twelve compiler-only
steps; only v2 receipts establish the LSP build identity. Packaging now pins
`SHA256SUMS.txt` in the smoke receipt; older receipts without that identity
remain historical and cannot pass this recheck. Use a freshly packaged candidate
rather than editing an old receipt to add the field.

The checker streams file hashes and changes no artifacts. Its JSON reports only a local
artifact recheck, with clean-machine evidence and publication approval both false. It does not
authenticate a publisher or replace the exact-commit CI, security-reporting, or separate-host
gates below. Regression command: `node --test tools/windows-preview/verify.test.mjs`.

## Local installation smoke

Use a package from the [current AMD64 release](#published-linux-and-windows-amd64-release)
or a source-built Go Stage 0 compiler with `fairyc doctor`. Run the smoke script
from the repository root with Node.js and the host's native build tools. It runs
the supplied compiler by absolute path, so the verification step needs no
global PATH change or separate Go or Bun installation.

### Windows AMD64

Install the Visual Studio Build Tools **Desktop development with C++**
workload with x64 MSVC and the Windows SDK. Use the published ZIP and its
SHA-256 sidecar, or build a local candidate with
`node tools/starter-smoke.mjs --package-local` from a clean commit. Use the
local candidate's `preview_candidate_archive` receipt field to find the ZIP and
its adjacent SHA-256 sidecar. The [candidate recheck](#recheck-a-retained-candidate)
also verifies the compiler and language server hashes and the other ZIP contents.

From PowerShell at the repository root, substitute the absolute path to the
ZIP and run:

```powershell
$zip = 'C:\path\to\fairyc-windows-amd64-preview-candidate.zip'
$expected = (Get-Content -LiteralPath "$zip.sha256" -Raw).Trim() -split '\s+', 2
if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $expected[0]) {
    throw 'Compiler ZIP SHA-256 mismatch'
}
$install = Join-Path ([IO.Path]::GetTempPath()) ("fairyc-" + [guid]::NewGuid())
Expand-Archive -LiteralPath $zip -DestinationPath $install
foreach ($line in (Get-Content -LiteralPath (Join-Path $install 'SHA256SUMS.txt'))) {
    if ($line -cnotmatch '^([0-9a-f]{64})  ([A-Za-z0-9_][A-Za-z0-9_.-]*)$') {
        throw 'Invalid installed checksum entry'
    }
    $hash, $name = $Matches[1], $Matches[2]
    if ((Get-FileHash -LiteralPath (Join-Path $install $name) -Algorithm SHA256).Hash -ne $hash) {
        throw "Installed file SHA-256 mismatch: $name"
    }
}
$fairyc = Join-Path $install 'fairyc.exe'
node tools/starter-smoke.mjs --installed $fairyc
```

The `doctor` step should report `windows/amd64`, `x86_64-windows-msvc`,
the selected MSVC toolset version, and the Windows SDK version.

### WSL with GNU Linux AMD64

Use the [Linux native toolchain baseline](../abi/linux-toolchain-v0.md) for
glibc, GCC or Clang, development headers and linker tools. Open a WSL shell in
a checkout on the Linux filesystem. To use the published Linux tarball, follow
the [archive verification and smoke steps](#verify-and-extract-the-linux-archive).
For a source build, use the Go toolchain selected by `go.mod`.

```bash
install_dir=$(mktemp -d "$HOME/fairyc-install-XXXXXX") &&
  go build -mod=readonly -trimpath -o "$install_dir/fairyc" ./cmd/fairyc &&
  node tools/starter-smoke.mjs --installed "$install_dir/fairyc"
```

The `doctor` step should report `linux/amd64`, `x86_64-linux-gnu`, GCC or
Clang, and glibc. It uses the native toolchain selected inside the distribution.

### Package a local Linux AMD64 candidate

From a clean Linux AMD64 checkout, run `node tools/linux-release/pack.mjs`
with Node.js, the Go toolchain listed in [the distribution notices](../../THIRD_PARTY_NOTICES.md#go-runtime-and-standard-library)
and GNU tar. The packer builds `fairyc` and `fairyc-lsp` from that commit,
with CGO disabled. It records the source revision and digests in
`.cache/linux-release-*/receipt.json`, verifies the archive round trip
and checks language server initialization and shutdown.

Use the candidate's `archive` and `checksum` paths from the receipt.

### Verify and extract the Linux archive

From the directory containing the tarball and its SHA-256 sidecar, verify the
archive and extract it into a fresh install directory.

```bash
sha256sum --check fairyc-linux-amd64-candidate.tar.gz.sha256
install_dir=$(mktemp -d)
tar -xzf fairyc-linux-amd64-candidate.tar.gz -C "$install_dir"
(cd "$install_dir" && sha256sum --check SHA256SUMS.txt)
```

From the repository root, run
`node tools/starter-smoke.mjs --installed "$install_dir/fairyc"` for each
reference native toolchain. See [the release example checks](../../VALIDATION.md#local-release-example-checks)
for file, path, arguments and binary stdin coverage.

### What to check

Both routes run `--version` and `doctor` in an empty directory, create a fresh
`hello-fairy` project, and generate and verify `fairy.lock`. The runner checks
semantic and native tests, builds and directly launches the resulting executable,
and exercises `fairyc run`. Native tests, builds, and runs cover development
and release profiles. Each step must exit zero with empty stderr. The starter
files, lock, and installed compiler must retain their SHA-256 hashes.

A successful run prints the `.cache/starter-smoke-*/receipt.json` path. The
`fairyc.local-install-smoke/v1` receipt records the platform, executable and
lock hashes, and all 14 steps. If a native prerequisite is missing, the
compiler's `doctor` command exits 6 and the runner stops at that step.
`--package-local` generates a separate release packaging receipt.

## Portability fixture

Use the extracted preview compiler to prepare a separate transfer fixture:

```text
node tools/windows-portability/prepare.mjs --compiler <extracted/fairyc.exe> --dumpbin <Hostx64/x64/dumpbin.exe>
```

Preparation needs Node, Go, MSVC and the Windows SDK on the build host. It records the exact
compiler identity, CGO setting, direct/delay-load DLL imports and file hashes, then checks the ZIP
round trip. The ZIP contains the compiler, two prebuilt native probes, a PowerShell verifier and
licenses; no source checkout, compiler cache or editor tooling is included.

On the receiving Windows/AMD64 host, `verify.ps1 -Receipt <new-receipt.json>` requires only Windows
PowerShell 5.1 or PowerShell 7. It verifies the bundle, creates/checks/tests a fresh starter, and
executes both native profiles with an empty child PATH. The probes exercise allocated bytes,
binary file reads/writes, sync/close and console output. Scratch data is removed; existing receipts
are never overwritten. The builder also runs this verifier locally, but that receipt explicitly
does not prove a clean host. Retain separate host/image and transfer evidence for that claim.

Current generated programs use `/MT`; the fixture requires only `kernel32.dll` in each image's
direct/delay-load import list. It does not enumerate dynamic DLL loads or establish compatibility
with every Windows version. A changed import stops preparation for dependency review. The separate
fixture does not replace the preview's native-build checks or promote target maturity.

Verifier regression check, using an already prepared bundle:

```text
node tools/windows-portability/test.mjs --bundle <extracted-bundle>
```

### Reported GRAM13 validation (2026-10-27)

The user reported successful validation on a separate physical laptop, GRAM13.
The original receiving-host JSON files are not present on the build host, so this
entry records the user's report rather than an independently inspected remote receipt.

- Candidate source revision: `1acc298e99182f530e8f1ba480c701dd8873e033`.
- Compiler SHA-256: `65c9c80834d9d858f3c34a95e76fb90e3ed651e83b54390e497992755bbd5e9a`.
  The reported pre/post-run hashes match the retained build-host candidate receipt.
- Transfer-fixture ZIP SHA-256: `24ef3776ba42b7164e1f6d0a6769379f4db6e14ba094ea930c9148df0a00403b`
  (build-host preparation identity; distinct from the compiler preview ZIP).
- Host: Windows 11 Pro 24H2, build `26100.9711`, x64; MSVC tools `14.51.36231`
  (`cl.exe 19.51.36248.0`) and Windows SDK `10.0.26100.0` installed.
- Transfer execution: ZIP checksum and nine internal file hashes/sizes matched;
  all seven verifier steps passed, with exit code 0 and an empty child PATH.
  This covers starter creation/checks/semantic tests and both prebuilt native probes.
- Fresh native compilation: all eleven commands returned 0. Both development and
  release passed native tests (one test each), built and linked new executables,
  directly executed those executables, and passed `fairyc run`.
- Receiving-host evidence: `fairyc-portability-verify-20261027-175035-results/portability-receipt.json`
  and `fairyc-native-verify-20261027-181502/results.json` under the laptop's Downloads;
  each directory also retains `REPORT.ko.txt`, and the native directory retains executables.

These separate-host execution and fresh-compilation results used installed development tools
and apply to the `1acc298e` candidate.

### Public distribution check (2026-10-27)

The build host checked GitHub without changing repository settings or publishing artifacts:

- The repository is public; the authenticated private-vulnerability-reporting API returns
  `enabled: true`. The unauthenticated [security overview](https://github.com/0disoft/fairyc/security)
  exposes the private report link. Following it anonymously reaches GitHub's login page
  with HTTP 200; no report was submitted and the authenticated submission form was not tested.
- The published [v0.1.0-preview.1](https://github.com/0disoft/fairyc/releases/tag/v0.1.0-preview.1)
  targets `682d6591d8db136e11e52ec5c01bdba454d9600e`. Anonymous downloads of its ZIP
  and checksum sidecar both return HTTP 200. The 4,648,779-byte ZIP matches its sidecar
  and GitHub asset digest: `d1dd38621691a92f99091f8b98d044cdf46739f0842a3264f9b9ff1ebe3fa73c`.
  These checks concern that older published artifact, not the GRAM13-tested candidate.
- At the time, remote `main` was `c7355d733adb609f894db16b268b69da9e11d31f`. The commit API
  returned HTTP 422 for candidate `1acc298e99182f530e8f1ba480c701dd8873e033`,
  and its workflow-run query returned no runs.

No workflow was dispatched during this historical check.

## Exact-candidate dispatch

Before publishing retained archives, dispatch Frontend once on a remote branch or tag pointing at
the exact candidate commit. Use `mode=full` and leave `candidate_sha` empty. Creating a branch
or tag starts no validation by itself. Confirm the completed run's source revision and both the
Windows and Linux results before publishing.

```text
gh workflow run frontend.yml --ref CANDIDATE_BRANCH_OR_TAG -f mode=full
gh workflow run web-release.yml --ref CANDIDATE_BRANCH_OR_TAG -f candidate_sha=FULL_CANDIDATE_SHA
```

For targeted Windows native validation, use `candidate_sha` with a full 40-character lowercase
hexadecimal commit SHA other than 40 zeroes. It overrides the mode and runs only the 10-minute
`Windows native target smoke` job. Use its result as evidence for that candidate's Windows smoke.

```text
gh workflow run frontend.yml --ref main -f candidate_sha=FULL_CANDIDATE_SHA
```

## Owners

- Primary owner: the `0disoft/fairyc` repository administrator performing the release
- Backup owner: none assigned for this experimental preview
- Escalation path: stop publication and return the decision to that administrator

## Validation

- Required validation names: `VALIDATION.md` (`smoke`, `check`, `docs`)
- Candidate gate: the extracted ZIP must pass `new`, `check`, locked check,
  semantic test, native test and run in both normal and release modes. The
  exact commit's `Windows native target smoke` CI job must pass. Triage other
  failed CI jobs and block on failures that affect the stable user path. Verify
  the ZIP and executable hashes against the retained candidate receipt.
- Public access gate: the repository is currently public. Before announcing
  a download, choose and verify a publicly accessible release location.
- Security gate: enable GitHub private vulnerability reporting on a public
  repository and verify that an unauthenticated visitor can find the private
  report route. Public issues are for nonsensitive bugs only.
- Release blocker status: any failed user-path step, relevant exact-commit CI
  failure, artifact hash mismatch, or unavailable private security-report route.
- Remaining operational risk: `v0.1.0` execution was verified on the build host.
  Windows native builds, tests and runs require x64 MSVC and the Windows SDK.

Only publish after the gates above have been checked. After publication,
download the ZIP from the public page, compare its hash with the approved
candidate, and repeat the README starter path. If a blocking defect is found,
stop new downloads, mark the release withdrawn or superseded and publish a
correction. Already downloaded copies cannot be recalled; retain their exact
hash and the defect notice. Avoid extra measurement workflow runs for this
preview: the C-relative 8% budget does not decide whether people can try the
compiler.

## Parser preview assessment

See [parser public-readiness](parser-public-readiness.md) for the reviewed Go
user path, native candidate boundary, retained local evidence and outstanding
publication checks. This assessment is not release approval and does not fill
the unassigned ownership or undecided blocker fields above.

## Web evidence for a candidate revision (3.29)

The [web candidate workflow](../../.github/workflows/web-release.yml)
runs independently through manual dispatch. For each candidate, dispatch
**Web candidate evidence** with its full 40-character commit SHA. The
artifact name is `web-candidate-<sha>`. Run it alongside native validation.
The native candidate record and archive gates remain unchanged. Never
infer browser support from a native CI result or a green workflow alone.

Use a clean checkout on Linux AMD64 with Go, Node.js, unzip, Emscripten
3.1.69 and Playwright 1.62.1 available to Node. The workflow installs its
tools outside the checkout. Use a fresh output path outside the checkout.

```sh
sha=$(git rev-parse HEAD)
node tools/release-web-record.mjs run "$sha" /tmp/web-candidate.json
node tools/release-web-record.mjs verify "$sha" /tmp/web-candidate.json
# Optional cross-check with the independently produced native record and archives
node tools/release-web-record.mjs verify "$sha" /tmp/web-candidate.json candidate.json /path/to/archives
```

The optional cross-check first requires matching revisions, then calls the
native archive verifier. It never changes a web verdict. The JSON verifier
checks consistency. Authenticate the artifact through the trusted workflow
or rerun it on the exact revision before making a release claim.

| Experimental profile | Required checks for `verified: true` |
| --- | --- |
| scalar | Build, checked Node loader, Chromium and Firefox module Workers |
| brownie | Reviewed source build, Node events, native comparison, Chromium and Firefox Workers including recovery |
| projection | Build, 1,000 projections in Node, physical WebGPU adapter with 1,000 draws and 4,096 matching pixels |

The `fairyc.web-candidate/v1` report gives the revision, target, tool
versions, compiler digest and a separate checks table per profile.
Each gate reports `passed` with results, `failed` with a reason or
`not-run` with a reason. A failed gate produces a nonzero exit after
writing the record. A missing prerequisite can leave a profile unverified
without blocking the other profiles. No adapter, ambiguous hardware or a
software fallback leaves hardware pixels unmeasured. On a suitable local
Linux host, `WEB_CHROME=1` selects installed Chrome and `WEB_VULKAN=1`
enables the Vulkan WebGPU probe. Check the adapter fields in the record.

For reproduction, use the recorded revision and tool versions. The runner
builds the scalar and projection examples in fresh directories. Each build
row includes the effective compiler arguments, linear memory, stack, source
and output hashes. The [Brownie adapter](../../examples/brownie_engine/README.md#reviewed-static-archives-in-322)
requires separately obtained Brownie 3.30.0 inputs from commit
`97d9b4e8c3647146bd2618b3342b2cc41db61b2e`. Set `BROWNIE_ENGINE` to the
staged engine directory and `BROWNIE_SDK` to its matching Linux SDK.
The runner pins the engine, checks the native inputs against
[reviewed hashes](../../tools/web-release/evidence.mjs), then compares
both events and eight signed cell round trips. Without those inputs the
public run cannot verify Brownie. Publish only the generated JSON.
The workflow uploads no SDK, engine sources, binaries or native archives.
None of these results promotes wasm32 to a stable target.
