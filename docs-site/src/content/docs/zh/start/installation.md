---
title: 安装与环境配置
description: 下载 v3.19.0 发布包或从源码构建 Stage 0 fairyc（v3.29.0 开发版），并确认 C 工具链已准备就绪。
---

GitHub Releases 已提供适用于 <strong>Linux GNU AMD64</strong> 与 <strong>Windows AMD64</strong> 的未签名预编译压缩包（`v3.19.0`），你也可以直接从仓库源码构建最新的 `main` 分支编译器（`v3.29.0` 开发版）。

| 安装方式 | 对应版本 / 基线 | 适用场景与范围 |
| --- | --- | --- |
| <strong>方式 A：发布包归档</strong> | `v3.19.0`（`2026-12-21`，提交 `eb1c8ad8`） | 无需 Go/Bun，在 Linux GNU AMD64 或 Windows AMD64 上直接使用 `fairyc` 和 `fairyc-lsp` |
| <strong>方式 B：从源码构建</strong> | `main` 开发构建（`3.29.0-dev`，提交 `f1843974`） | 体验 `v3.20`–`v3.29` 新特性或参与编译器开发 |

## 准备原生 C 工具链（通用前提）

`fairyc check` 与解释器模式的 `fairyc test` 不调用 C 编译器，但生成原生可执行文件的 `fairyc build`、`fairyc run` 与 `fairyc test --native` 需要宿主平台 C 工具链：

- <strong>Windows（AMD64）</strong>：安装 Visual Studio 2022 17.11 或更高版本 / Build Tools（*使用 C++ 的桌面开发*工作负载，包含 <strong>MSVC x64 C/C++ 编译器</strong> 和 <strong>Windows SDK</strong>）。无需 WSL2。
- <strong>Linux（GNU AMD64）</strong>：确保 `PATH` 中有可用的 `gcc`（推荐）或 `clang`。

## 方式 A：使用 `v3.19.0` 预编译发布包

前往 [GitHub Releases（`v3.19.0`）](https://github.com/0disoft/fairyc/releases/tag/v3.19.0) 下载对应平台的归档文件与 `.sha256` 校验文件：

- <strong>Linux GNU AMD64</strong>：`fairyc-linux-amd64-candidate.tar.gz`（SHA-256：`2577f80878598f2d8c316897618106792f71e4de36531a609ec603c7fff1319f`）
- <strong>Windows AMD64</strong>：`fairyc-windows-amd64-preview-candidate.zip`（SHA-256：`7a65abbddaca1b31eff6ff93ac7c30bdc50080b3599ab859ba04689b630e2eeb`）

解压前先校验 SHA-256，将许可证文件与可执行文件放在同一目录，然后确认版本号：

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

`fairyc --release-version` 与 `fairyc-lsp --release-version` 均应输出 `v3.19.0`。预编译二进制文件在运行时不依赖 Go 或 Bun。

## 方式 B：从仓库源码构建最新 `fairyc`（`main` / `v3.29.0`）

若需从源码构建最新 `main` 分支，请先准备 <strong>Git、Go 和 Bun</strong>，然后克隆 [fairyc GitHub 仓库](https://github.com/0disoft/fairyc)并进入根目录：

```bash
git clone https://github.com/0disoft/fairyc.git
cd fairyc
```

在 `fairyc` 仓库根目录下运行：

```powershell
bun tools/run-go.ts build -mod=readonly -trimpath -o build/fairyc.exe ./cmd/fairyc
```

在 Linux 上，请将输出参数改为 `-o build/fairyc`。随后可以将 `build/` 添加到 `PATH` 环境变量中（或者直接通过 `./build/fairyc.exe` 调用）。

## 验证安装与 C 工具链

运行 `--version`、`doctor` 和 `targets`：

```powershell
fairyc --version
fairyc doctor
fairyc targets
```

`main` 源码构建（`v3.29.0`）的 `--version` 输出示例：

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

运行 `fairyc targets` 时，`x86_64-windows-msvc` 和 `x86_64-linux-gnu` 都会显示 `supported: no`。这仅说明 Stage 0 阶段的正式规范一致性尚不完整——只要 `fairyc doctor` 检测到你的 C 工具链，就可以正常进行本地构建和运行。
