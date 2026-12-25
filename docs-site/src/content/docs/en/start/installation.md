---
title: Installation and Setup
description: Download the v4.38.0 release or build the Stage 0 fairyc compiler (4.38.0-dev) from source, and verify your C toolchain.
---

Prebuilt unsigned archives for **Linux GNU AMD64** and **Windows AMD64** are published on GitHub Releases (`v4.38.0`). This release covers the compiler and LSP only; independent operator verification is incomplete. You can also build the latest `main` compiler (`4.38.0-dev`) from source.

| Install Method | Target Version / Snapshot | Best For |
| --- | --- | --- |
| **Option A: Release Archive** | `v4.38.0` (`2026-12-23`, commit `972726047`) | Using `fairyc` and `fairyc-lsp` on Linux GNU AMD64 or Windows AMD64 without Go or Bun |
| **Option B: Build from source** | `main` source build (`4.38.0-dev`) | Testing `v4.38` features or contributing to the compiler |

## Host C Toolchain (Shared Prerequisite)

`fairyc check` and interpreter-mode `fairyc test` run without a C compiler, whereas native `fairyc build`, `fairyc run`, and `fairyc test --native` require a platform C toolchain:

- **Windows (AMD64)**: Visual Studio 2022 17.11 or later / Build Tools (*Desktop development with C++* workload, **MSVC x64 C/C++ compiler** and **Windows SDK**). WSL2 is not required.
- **Linux (GNU AMD64)**: `gcc` (preferred) or `clang` available on `PATH`.

## Option A: Prebuilt `v4.38.0` Release Archives

Download the archive and matching `.sha256` sidecar from [GitHub Releases (`v4.38.0`)](https://github.com/0disoft/fairyc/releases/tag/v4.38.0):

- **Linux GNU AMD64**: `fairyc-linux-amd64-candidate.tar.gz` (SHA-256: `13f28df72f067171a5453d31d53d39b5bebb58e18aec413629a09eb635dba9bd`)
- **Windows AMD64**: `fairyc-windows-amd64-preview-candidate.zip` (SHA-256: `04edd5e04f7283e7de78c793ed3848e550e6b22188f60792754579cc3248809d`)

Verify the archive checksum before extracting, keep the license files next to the executables, and confirm the release version:

```powershell
# Windows (PowerShell)
Get-FileHash .\fairyc-windows-amd64-preview-candidate.zip -Algorithm SHA256
Expand-Archive .\fairyc-windows-amd64-preview-candidate.zip -DestinationPath .\fairyc-v4.38.0
.\fairyc-v4.38.0\fairyc.exe --release-version
```

```bash
# Linux (bash)
sha256sum -c fairyc-linux-amd64-candidate.tar.gz.sha256
mkdir -p fairyc-v4.38.0 && tar -xzf fairyc-linux-amd64-candidate.tar.gz -C fairyc-v4.38.0
./fairyc-v4.38.0/fairyc --release-version
```

Both `fairyc --release-version` and `fairyc-lsp --release-version` should print `v4.38.0`. Prebuilt binaries do not require Go or Bun at runtime.

## Option B: Build `fairyc` from Source (`main` / `4.38.0-dev`)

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

Example `--version` output for a `main` source build (`4.38.0-dev`; `compiler`, `revision`, and `modified` vary with your checkout):

```text
Fairy C Stage 0
product: 4.38.0-dev
compiler: development
sdk: fairyc-sdk-stdlib/0 2.0.0
language: fairyc-language/21
default console: fairyc-language/23 (SDK 2.2.0)
runtime: fairyc-runtime/0
revision: unknown
modified: unknown
```

When you run `fairyc targets`, both `x86_64-windows-msvc` and `x86_64-linux-gnu` display `supported: no`. That reflects incomplete formal spec conformance in Stage 0—your local builds and runs are ready as soon as `fairyc doctor` detects your C toolchain.
