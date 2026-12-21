---
title: Installation and Setup
description: Download the v3.19.0 release or build the Stage 0 fairyc compiler (v3.29.0 dev) from source, and verify your C toolchain.
---

Prebuilt unsigned archives for **Linux GNU AMD64** and **Windows AMD64** are published on GitHub Releases (`v3.19.0`). You can also build the latest `main` compiler (`v3.29.0` development surface) from source.

| Install Method | Target Version / Snapshot | Best For |
| --- | --- | --- |
| **Option A: Release Archive** | `v3.19.0` (`2026-12-21`, commit `eb1c8ad8`) | Using `fairyc` and `fairyc-lsp` on Linux GNU AMD64 or Windows AMD64 without Go or Bun |
| **Option B: Build from source** | `main` development build (`3.29.0-dev`, commit `f1843974`) | Testing `v3.20`–`v3.29` features or contributing to the compiler |

## Host C Toolchain (Shared Prerequisite)

`fairyc check` and interpreter-mode `fairyc test` run without a C compiler, whereas native `fairyc build`, `fairyc run`, and `fairyc test --native` require a platform C toolchain:

- **Windows (AMD64)**: Visual Studio 2022 17.11 or later / Build Tools (*Desktop development with C++* workload, **MSVC x64 C/C++ compiler** and **Windows SDK**). WSL2 is not required.
- **Linux (GNU AMD64)**: `gcc` (preferred) or `clang` available on `PATH`.

## Option A: Prebuilt `v3.19.0` Release Archives

Download the archive and matching `.sha256` sidecar from [GitHub Releases (`v3.19.0`)](https://github.com/0disoft/fairyc/releases/tag/v3.19.0):

- **Linux GNU AMD64**: `fairyc-linux-amd64-candidate.tar.gz` (SHA-256: `2577f80878598f2d8c316897618106792f71e4de36531a609ec603c7fff1319f`)
- **Windows AMD64**: `fairyc-windows-amd64-preview-candidate.zip` (SHA-256: `7a65abbddaca1b31eff6ff93ac7c30bdc50080b3599ab859ba04689b630e2eeb`)

Verify the archive checksum before extracting, keep the license files next to the executables, and confirm the release version:

```powershell
# Windows (PowerShell)
Get-FileHash .\fairyc-windows-amd64-preview-candidate.zip -Algorithm SHA256
Expand-Archive .\fairyc-windows-amd64-preview-candidate.zip -DestinationPath .\fairyc-v3.19.0
.\fairyc-v3.19.0\fairyc.exe --release-version
```

```bash
# Linux (bash)
sha256sum -c fairyc-linux-amd64-candidate.tar.gz.sha256
mkdir -p fairyc-v3.19.0 && tar -xzf fairyc-linux-amd64-candidate.tar.gz -C fairyc-v3.19.0
./fairyc-v3.19.0/fairyc --release-version
```

Both `fairyc --release-version` and `fairyc-lsp --release-version` should print `v3.19.0`. Prebuilt binaries do not require Go or Bun at runtime.

## Option B: Build `fairyc` from Source (`main` / `v3.29.0`)

To build the latest Stage 0 compiler from source, ensure **Git, Go, and Bun** are installed, then clone the [fairyc GitHub repository](https://github.com/0disoft/fairyc) and move into the repository root:

```bash
git clone https://github.com/0disoft/fairyc.git
cd fairyc
```

From the `fairyc` repository root:

```powershell
bun tools/run-go.ts build -mod=readonly -trimpath -o build/fairyc.exe ./cmd/fairyc
```

On Linux, use `-o build/fairyc`. Add `build/` to your `PATH` (or invoke `./build/fairyc.exe` directly).

## Verifying the Installation and C Toolchain

Run `--version`, `doctor`, and `targets`:

```powershell
fairyc --version
fairyc doctor
fairyc targets
```

Example `--version` output for a `main` source build (`v3.29.0`):

```text
Fairy C Stage 0
product: 3.29.0-dev
compiler: development
sdk: fairyc-sdk-stdlib/0 2.0.0
language: fairyc-language/21
default console: fairyc-language/23 (SDK 2.2.0)
runtime: fairyc-runtime/0
revision: unknown
modified: unknown
```

When you run `fairyc targets`, both `x86_64-windows-msvc` and `x86_64-linux-gnu` display `supported: no`. That reflects incomplete formal spec conformance in Stage 0—your local builds and runs are ready as soon as `fairyc doctor` detects your C toolchain.
