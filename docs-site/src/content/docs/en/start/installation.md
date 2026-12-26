---
title: Installation and Setup
description: Download the v4.43.0 release or build the Stage 0 fairyc compiler (4.43.0-dev) from source, and verify your C toolchain.
---

Prebuilt unsigned archives for **Linux GNU AMD64** and **Windows AMD64** are published on GitHub Releases (`v4.43.0`). This release covers the compiler and LSP only; independent operator verification is incomplete. You can also build the latest `main` compiler (`4.43.0-dev`) from source.

| Install Method | Target Version / Snapshot | Best For |
| --- | --- | --- |
| **Option A: Release Archive** | `v4.43.0` (`2026-12-26`, commit `68308e259`) | Using `fairyc` and `fairyc-lsp` on Linux GNU AMD64 or Windows AMD64 without Go or Bun |
| **Option B: Build from source** | `main` source build (`4.43.0-dev`) | Testing `v4.43` features or contributing to the compiler |

## Host C Toolchain (Shared Prerequisite)

`fairyc check` and interpreter-mode `fairyc test` run without a C compiler, whereas native `fairyc build`, `fairyc run`, and `fairyc test --native` require a platform C toolchain:

- **Windows (AMD64)**: Visual Studio 2022 17.11 or later / Build Tools (*Desktop development with C++* workload, **MSVC x64 C/C++ compiler** and **Windows SDK**). WSL2 is not required.
- **Linux (GNU AMD64)**: `gcc` (preferred) or `clang` available on `PATH`.

## Option A: Prebuilt `v4.43.0` Release Archives

Download the archive and matching `.sha256` sidecar from [GitHub Releases (`v4.43.0`)](https://github.com/0disoft/fairyc/releases/tag/v4.43.0):

- **Linux GNU AMD64**: `fairyc-linux-amd64-candidate.tar.gz` (SHA-256: `f901c0988f2c70fcc841449992121f6d0d856cf2917be93da9cbd7ae27a22b26`)
- **Windows AMD64**: `fairyc-windows-amd64-preview-candidate.zip` (SHA-256: `025afe95816253c16652d2331270bc1090c2eeda0e0056056be2eeaa1916f0ed`)

Verify the archive checksum before extracting, keep the license files next to the executables, and confirm the release version:

```powershell
# Windows (PowerShell)
Get-FileHash .\fairyc-windows-amd64-preview-candidate.zip -Algorithm SHA256
Expand-Archive .\fairyc-windows-amd64-preview-candidate.zip -DestinationPath .\fairyc-v4.43.0
.\fairyc-v4.43.0\fairyc.exe --release-version
```

```bash
# Linux (bash)
sha256sum -c fairyc-linux-amd64-candidate.tar.gz.sha256
mkdir -p fairyc-v4.43.0 && tar -xzf fairyc-linux-amd64-candidate.tar.gz -C fairyc-v4.43.0
./fairyc-v4.43.0/fairyc --release-version
```

Both `fairyc --release-version` and `fairyc-lsp --release-version` should print `v4.43.0`. Prebuilt binaries do not require Go or Bun at runtime.

## Option B: Build `fairyc` from Source (`main` / `4.43.0-dev`)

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

Example `--version` output for a `main` source build (`4.43.0-dev`; `compiler`, `revision`, and `modified` vary with your checkout):

```text
Fairy C Stage 0
product: 4.43.0-dev
compiler: development
sdk: fairyc-sdk-stdlib/0 2.0.0
language: fairyc-language/21
default console: fairyc-language/23 (SDK 2.2.0)
runtime: fairyc-runtime/0
revision: unknown
modified: unknown
```

When you run `fairyc targets`, both `x86_64-windows-msvc` and `x86_64-linux-gnu` display `supported: no`. That reflects incomplete formal spec conformance in Stage 0—your local builds and runs are ready as soon as `fairyc doctor` detects your C toolchain.
