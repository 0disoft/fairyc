# Fairy C

[English](README.md) | [한국어](README.ko.md) | [Español](README.es.md) | **中文** | [Français](README.fr.md) | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — 拿着青绿色 C 徽章的猫妖精" width="540">
  </picture>
</p>

Fairy C（`.fy`）是一门实验性原生系统编程语言，面向需要可预测内存所有权与 C 调用开销、且不依赖垃圾回收或重型运行时的小型可执行程序与库。已发布的 `fairyc` 编译器（`v4.38.0`）是用 Go 编写的 Stage 0 原型，会将通过验证的程序降级为 C11，并借助系统 C 工具链构建原生二进制文件。

**`v4.38.0` 仅覆盖编译器与 LSP。** 独立操作员验证尚未完成，[Brownie 过渡评审](VALIDATION.md#brownie-transition-review)仍处于暂停状态。

[文档](docs-site/src/content/docs/zh/index.md) ·
[语言参考](docs/development/source-of-truth-language-and-backend.md) ·
[CLI 契约](docs/cli/stable-cli-contract-v0.md) ·
[发布版本](https://github.com/0disoft/fairyc/releases)

> [!WARNING]
> 在 `v7.7.0` 发布之前，不建议将 Fairy C 用于重要项目。
> `v7.0.0` 发布后，之前的所有版本及其下游依赖将被移除。

## 设计目标

Fairy C 面向实用系统编程，聚焦以下目标（参见[产品简介](docs/product/00-product-brief.md)）：

- **小巧、可预测的可执行文件**：不依赖垃圾回收器或重型必选运行时，内存分配与清理（`resource`/`drop`）在源码中显式表达。
- **快速的编辑-检查-构建循环**：通过 `fairyc check` 以及 MIR、原生对象/镜像和 Wasm 链接的已验证复用缩短迭代时间。
- **受控的构建产物**：避免像 Rust 的 `target/` 那样在构建时堆积大量中间产物，将构建输出与缓存维持在较小且可管理的范围内（参见[构建体积占用](#构建体积占用)）。
- **嵌入式与底层友好**：保持可预测的内存布局、直接的 `extern C` 互操作、面向 `riscv64-none-elf` 等裸机目标及受限环境的浏览器 `wasm32` 库配置。
- **一致的安全陷阱**：即使在 release 构建中，也不会静默关闭整数溢出或边界检查陷阱。

*（以上为设计目标；当前 Stage 0 的实际支持范围与测量边界请参见[构建体积占用](#构建体积占用)和[项目状态与文档](#项目状态与文档)。）*

## 概览

- **显式资源所有权**：`resource` 类型自带 `drop { ... }` 代码块，存活值离开作用域时会自动执行清理，无需依赖手动成对调用 `free()`。
- **编译期借用检查**：支持只读借用（`view T`）和独占可变借用（`edit T`），在编译期阻止重叠可变冲突和悬垂引用。
- **受检算术与显式错误处理**：整数溢出、除零和越界访问会触发陷阱（trap）而不会静默回绕；`result[T, E]` 必须显式处理或使用 `try` 传播。同时支持 binary32（`f32`）算术及受检转换（`v3.12`–`v3.14`）。
- **显式能力标签**：函数签名需显式声明副作用，例如 `@effects(console)` 或 `@effects(filesystem)`。
- **受检的 C ABI 边界**：通过 `extern C` 所有权契约（`@ffi_release`、`borrow`、`consume`、`retain`、`out owned`）调用现有 C API，或通过 `fairyc build-lib` 将 Fairy C 函数导出为静态库和 C 头文件。
- [原生内存操作](docs/language/0005-surface-syntax-v0.md#native-memory-operations)涵盖裸指针、SIMD 和 Linux x86-64 内联汇编。在 `unsafe` 中，开发者须保证裸指针的访问范围和生命周期。所有权和借用检查仍然有效。

基于 Go 的 Stage 0 编译器支持 C11、面向部分 Linux 目标的 LLVM 原生后端，以及实验性的 `wasm32-unknown-emscripten` 浏览器库目标（`v3.5`–`v4.38`，含 `Frames v2` 与语言 24 浏览器一致性）。固定宽度向量支持范围可通过 `fairyc capabilities --matrix --json` 查看。

[Fairy C · fairyc-language/23 · SDK 2.2.0](docs/language/0030-public-boundaries.md) · 可选[语言 24 执行契约](docs/language/0031-execution-contracts.md) · [`std.scratch`](docs/language/0032-fixed-scratch.md) · [`std.engine`](docs/language/0033-engine-math.md)（[语言 22 参考](docs/language/0021-language-sdk.md)）

```fairyc
use std.bytes
use std.io

@effects(console)
greet() -> i32 fails bytes.BufferError {
    var buf := try bytes.with_capacity(64)
    _: usize = try bytes.append(edit buf, b"Hello, Fairy C!\n")
    data := bytes.view(view buf)
    written := io.write_bytes(data) catch err {
        return 1
    }
    return 0
}

@effects(console)
main() -> i32 {
    code := greet() catch err {
        return 1
    }
    return code
}
```

*（说明：`buf` 是一个 `bytes.Buffer` 资源，在 `greet()` 返回时会自动清理。）*

<a id="human-quickstart"></a>
## 快速开始

### 安装

<!-- published-release:start -->
请下载适用于 Linux GNU AMD64 或 Windows AMD64 的 [v4.38.0 发布版本及 SHA-256 校验文件](docs/ops/release.md#published-linux-and-windows-amd64-release)。解压前请先校验压缩包，将许可证文件与可执行文件保存在一起，并运行 `fairyc --release-version` 确认已安装版本。
<!-- published-release:end -->

预编译的 `fairyc` 与 `fairyc-lsp` 二进制文件在运行时无需 Go 或 Bun：

- **Windows (amd64)**：请安装 [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc)（*使用 C++ 的桌面开发*工作负载）以启用原生编译与测试。不需要 WSL2。
- **Linux (GNU amd64)**：请安装 GCC（推荐）或 Clang 以进行原生构建（参见 [Task Manager CLI 示例](examples/task_manager_cli/README.md)）。
- **从源码构建（`v4.38.0`）**：参见 [构建 Windows 编译器](DEVELOPMENT.md#building-the-windows-compiler-binary) 或 [参与贡献](CONTRIBUTING.md)。

运行 `fairyc doctor` 检查主机 C 工具链识别情况，或参照[安装冒烟测试指南](docs/ops/release.md#local-installation-smoke)。即使未安装 C 工具链，也可以运行源码检查（`fairyc check`）。

### 创建、检查、测试与运行

`fairyc new` 会在不覆盖现有目录的前提下默认创建 `v3`（`fairyc-language/23`）入门项目包（`fairy.toml`、`src/main.fy`、`tests/main.fy`、`README.md`、`.gitignore`）：

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

在 Windows AMD64（Visual Studio 2022 17.11 或更高版本）和 Linux AMD64 GCC 上，请先运行 `fairyc prepare --all` 生成[原生构建与运行锁定信息](docs/cli/command-contract.md#stable-build-policy)，再运行 `fairyc build --locked` 或 `fairyc run --locked`（加上 `--dry-run --json` 可在不写入锁文件的前提下预览变更）。

语言 20 项目请先运行 `fairyc migrate --plan`；语言 22 项目请在 `--write` 前运行 `fairyc migrate --from 2 --to 3 --check --json` 查看已验证的契约差异。如需启用[语言 24 执行契约](docs/language/0031-execution-contracts.md)，请给 `fairyc new` 传入 `--template v4`，或运行 `fairyc migrate --from 3 --to 4 --check --json`（并在执行 `--write --accept-effects <sha256>` 前用 `--plan-effects --json` 审阅公开副作用变更）。运行 `check --locked` 前请务必先执行 `fairyc lock`。参见[语言 21 迁移指南](docs/adr/0577-language-21-ownership-and-explicit-locks.md)与[语言 23 公开边界](docs/language/0030-public-boundaries.md)。使用 `fairyc test --list --json` 查看测试标识，或使用 `--native` 将每个测试编译为独立原生二进制文件并运行。

使用 `fairyc doctor --workspace --json` 检查源码、工具链、缓存及离线就绪状态。[已审阅构建（Reviewed builds）](docs/adr/0586-reviewed-build-evidence.md)会在不改动已批准源码锁的前提下记录原生输入信息。

## CLI 命令

| 命令 | 用途 |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | 创建控制台（默认 `v3` / 语言 23，可选 `v4` 为语言 24，语言 22 使用 `v2`，语言 21 使用 `v1`）或 Win32 桌面入门项目包 |
| `fairyc check [--locked]` | 检查语法、类型、借用和副作用，不修改 `fairy.lock` |
| `fairyc check --locked --cache` | [在包和模块编辑间复用已验证的 MIR](docs/adr/0581-module-and-nominal-mir-reuse.md) |
| `fairyc effects --json [--trace]` | 查看[语言 24 执行契约](docs/language/0031-execution-contracts.md)开销（`alloc`、`wait`、`device`、`submit`）与 `E7103` 违规追踪 |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | [在 Linux AMD64 GCC 和 Windows AMD64 MSVC 上准备原生构建、运行或 Linux 宿主库锁定信息](docs/cli/command-contract.md#workspace-preparation) |
| `fairyc lock [--native]` | 将源码及可选的原生输入信息记录到 `fairy.lock` |
| `fairyc package-bundle export --v2 [--mixed-modules]` / `verify` / `import` / `build` | [校验作用域签名者、复用匹配包或可选独立模块并记录构建证据](docs/adr/0585-signed-package-bundles-v2.md) |
| `fairyc package-bundle export` / `import` | [离线传递已签名的包缓存记录](docs/adr/0579-package-reuse-and-signed-bundles.md) |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | 检查 C 头文件、校验目标感知的 ABI 绑定、对比头文件升级差异并建议句柄契约 |
| `fairyc ffi-check <module> --header <header>` | [检查 C 适配器声明](docs/adr/0582-ffi-contract-and-header-checks.md)与所有权报告 |
| `fairyc ffi-wrap <module> [--results [--review <report.json>]] [--check <header>]` | 生成或检查 C11 所有权辅助函数与失败感知句柄结果 |
| `fairyc ownership-diff --contracts <dir> [candidate]` / `--callers` | 审查语言 23 `v7` 所有权契约及调用方兼容性 |
| `fairyc ownership-diff --templates <before> <after>` | 对比[泛型签名与返回来源](docs/adr/0584-generic-reuse-and-contract-review.md) |
| `fairyc ownership-diff <before> <after>` | 在两个工作区之间对比[公开所有权契约](docs/adr/0578-dependent-resources-and-ownership-review.md) |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | 检查格式或预览自动修复 |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | 预览并应用经审阅的语言 24 迁移（亦支持 `--from 2 --to 3` 与 `--plan`） |
| `fairyc build [--release] [--locked]` | 在 `build/` 下编译原生可执行文件（Linux AMD64 GCC 复用未变更对象，Windows AMD64 MSVC 复用已验证镜像） |
| `fairyc build --plan \| --locked --cache --explain-cache[=v2] --timings` | 生成构建计划并在 stderr 输出镜像复用、MIR 决策与原生调用信息 |
| `fairyc run [--release] [--locked] [-- <args...>]` | 构建并运行临时原生二进制文件，透传标准输入与退出码 |
| `fairyc test [--native] [--release] [--locked]` | 在语义解释器中或作为独立原生二进制运行测试 |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | 构建供 C 调用的静态库归档及生成的头文件（Linux GNU AMD64 宿主库使用 `--host-library --locked [--release] --output <build/library.so>`） |
| `fairyc package [--locked] [--json]` | 构建并校验 Windows 桌面应用的未签名便携式 ZIP |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `layout` / `emit` / `profile` | 检查生成代码、分发阈值、优化报告、struct/SoA 布局、IR/汇编与 PGO 性能配置 |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | 离线查看内置语言元数据与独立示例程序 |
| `fairyc capabilities --matrix --json` / `--frame-contract --json` | 查询后端、固定宽度向量与浏览器帧契约支持情况 |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | 输出诊断代码修复建议或追踪所有权路径 |
| `fairyc doctor` / `fairyc targets` | 检查主机 C 工具链配置与目标平台支持情况 |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | [构建实验性浏览器 Wasm 库](docs/abi/wasm32-emscripten.md)（含 `--plan --frame-contract --frame-buffer-v2`）、TypeScript 声明与链接缓存 |

*`fairyc experimental ...` 子命令为不稳定的编译器开发内部工具。短别名 `fyc` 已预留但尚未启用（不使用 `fc`）。*

## C 互操作、浏览器 WebAssembly 与 Windows 桌面应用

- **资源清理**：尝试 [SQLite](examples/sqlite_resource/README.md)（含失败感知 `results/`）、[zlib](examples/zlib_resource/README.md) 和 [libpng](examples/libpng_resource/README.md) 示例，覆盖成功调用、获取失败、提前返回和多资源所有权验证（`bind --suggest-contracts` 与 `ffi-check --ownership-report --strict`）。
- **依赖生命周期**：[追踪共享别名、提前关闭子资源并在编辑器中检查所有权](docs/adr/0583-dependent-cleanup-and-editor-ownership.md)（含 `v3.25` 调用方所有权叠加提示）。
- **C 互操作性**：使用 `extern C` 导入外部 C 函数以及调用期有界的同步非捕获回调（参见 [C 回调互操作示例](examples/c_interop_callback/README.md)），或在 Windows amd64 与 Linux GNU amd64 上通过 [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) 为 C 调用方导出标量与结构体 ABI（参见[已安装 C 调用方检查](VALIDATION.md#local-release-candidate-checks)）。
- 在 [SQLite 所有权示例](examples/sqlite_resource/README.md)中沿着七条路径追踪连接与语句的清理过程。
- [在文件扫描中追踪 SQLite 所有权](examples/sqlite_index/README.md#trace-ownership-during-a-real-scan)并复现两条编译期所有权诊断。
- **浏览器 WebAssembly 与 `f32`（`v3.5`–`v4.38`，实验性）**：了解 [`wasm32-unknown-emscripten` 配置](docs/abi/wasm32-emscripten.md)、[`f32` 算术](docs/adr/0605-f32-arithmetic.md)、受检 JS/TypeScript 绑定（`--bindings`）、`Frames v2`（`--frame-buffer-v2`，[v3.40 说明](docs/ops/v3.40.0-notes.md)）、已验证 Wasm 链接缓存（`--cache`）以及 Brownie Wasm [引擎](examples/brownie_engine/README.md)、[单元](examples/brownie_cells/README.md)与[运行时](examples/brownie_runtime/README.md)示例。
- **Windows 桌面应用**：通过 `fairyc new my-tool --uid example.my-tool --template win32` 生成独立 Win32 入门模板，再运行 `cd my-tool`, `fairyc lock`, `fairyc check --locked` 和 `fairyc package --json` 构建并验证便携式 ZIP（需 Windows x64、MSVC 和 Windows SDK）。详见 [Win32 桌面工具](tools/win32_app/README.md)、[最小 Win32 GUI 示例](examples/win32_minimal/README.md) 与 [Win32 异步任务模块](modules/win32_jobs/README.md)。

## 构建体积占用

在 [仅 Fairy 的 `v3.29.0 · 2026-12-22` 快照](docs/benchmarks/fairy-20261222/README.md)（`many-modules`，16 个模块，Ubuntu/amd64 `dev`，不含编译器与 C 工具链）中，连续 20 次源码编辑后保留的构建产物与缓存总计为 **486.4 KiB**（`498,119` 字节）。跨语言对比与测量边界请参见[基准测试方法论](docs/benchmarks/README.md)和[文件搜索 CLI 基准测试](docs/benchmarks/file-search/README.md)。

## 项目状态与文档

**[v4.38.0 · 发行说明](docs/ops/v4.38.0-notes.md)** — [`riscv64-none-elf`](examples/rv64_board/README.md) · [`x86_64-none-elf`](examples/x86_64_board/README.md)。仅生成实验性 ELF 目标文件，需要为开发板提供启动代码和链接脚本。

[Apple Silicon 开发预览](docs/abi/apple-silicon-preview.md)使用独立的 macOS ARM64 目标和安装检查流程。

本仓库托管 Stage 0 Go 原型编译器及语言契约，并非自举编译器或生产级发行版。

| 主题 | 文档 |
| --- | --- |
| 架构与语言规范 | [ARCHITECTURE.md](ARCHITECTURE.md) · [语言与后端](docs/development/source-of-truth-language-and-backend.md) · [语言 23](docs/language/0030-public-boundaries.md) · [语言 24](docs/language/0031-execution-contracts.md) |
| 文档与权威索引 | [docs/README.md](docs/README.md) · [权威源索引](docs/development/source-of-truth.md) |
| CLI 契约与验证 | [稳定 CLI 契约](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| 阶段进度与原型示例 | [阶段状态](docs/development/phase-status.md) · [实现状态](docs/development/implementation-status.md) · [原型使用说明](docs/development/prototype-usage.md) |
| 贡献指南 | [CONTRIBUTING.md](CONTRIBUTING.md) |

## 问题反馈与安全

请在 [GitHub Issues](https://github.com/0disoft/fairyc/issues) 提交缺陷报告与反馈，并附上 `fairyc --release-version`（或提交哈希）、操作系统与 C 工具链版本、最小可复现示例、预期与实际行为以及编译器诊断输出。

请勿在公开 Issue 中发布凭据、机密源码或漏洞详情；安全问题请直接向维护者私下报告。

## 许可证

项目自有组件采用 [Apache-2.0 WITH LLVM-exception](LICENSING.md)（[LICENSE](LICENSE) · [LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION)）许可（`editors/` 下的编辑器包使用 `Apache-2.0`）。适用范围与第三方声明请参阅 [LICENSING.md](LICENSING.md)、[NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
