# Fairy C

[English](README.md) | [한국어](README.ko.md) | [Español](README.es.md) | **中文** | [Français](README.fr.md) | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — 拿着青绿色 C 徽章的猫妖精" width="540">
  </picture>
</p>

Fairy C（`.fy`）是一门实验性原生系统编程语言，面向需要可预测内存所有权与 C 调用开销、且不依赖垃圾回收或重型运行时的小型可执行程序与库。当前的 `fairyc` 编译器是用 Go 编写的 Stage 0 原型，会将通过验证的程序降级为 C11，并借助系统 C 工具链构建原生二进制文件。

[文档](docs-site/src/content/docs/zh/index.md) ·
[语言参考](docs/development/source-of-truth-language-and-backend.md) ·
[CLI 契约](docs/cli/stable-cli-contract-v0.md) ·
[发布版本](https://github.com/0disoft/fairyc/releases)

## 概览

- **显式资源所有权**：`resource` 类型自带 `drop { ... }` 代码块，存活值离开作用域时会自动执行清理，无需依赖手动成对调用 `free()`。
- **编译期借用检查**：支持只读借用（`view T`）和独占可变借用（`edit T`），在编译期阻止重叠可变冲突和悬垂引用。
- **受检算术与显式错误处理**：整数溢出、除零和越界访问会触发陷阱（trap）而不会静默回绕；`result[T, E]` 必须显式处理或使用 `try` 传播。
- **显式能力标签**：函数签名需显式声明副作用，例如 `@effects(console)` 或 `@effects(filesystem)`。
- **受控的 C ABI 边界**：通过 `extern C` 调用现有 C API，或通过 `fairyc build-lib` 将 Fairy C 函数导出为静态库和 C 头文件。
- [原生内存操作](docs/language/0005-surface-syntax-v0.md#native-memory-operations)涵盖裸指针、SIMD 和 Linux x86-64 内联汇编。在 `unsafe` 中，开发者须保证裸指针的访问范围和生命周期。所有权和借用检查仍然有效。

[Fairy C · fairyc-language/22 · SDK 2.2.0](docs/language/0021-language-sdk.md)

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
请下载适用于 Linux GNU AMD64 或 Windows AMD64 的 [v2.95.0 发布版本及 SHA-256 校验文件](docs/ops/release.md#published-linux-and-windows-amd64-release)。解压前请先校验压缩包，将许可证文件与可执行文件保存在一起，并运行 `fairyc --release-version` 确认已安装版本。
<!-- published-release:end -->

预编译的 `fairyc` 与 `fairyc-lsp` 二进制文件在运行时无需 Go 或 Bun：

- **Windows (amd64)**：请安装 [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc)（*使用 C++ 的桌面开发*工作负载）以启用原生编译与测试。不需要 WSL2。
- **Linux (GNU amd64)**：请安装 GCC（推荐）或 Clang 以进行原生构建（参见 [Task Manager CLI 示例](examples/task_manager_cli/README.md)）。
- **从源码构建**：参见 [构建 Windows 编译器](DEVELOPMENT.md#building-the-windows-compiler-binary) 或 [参与贡献](CONTRIBUTING.md)。

运行 `fairyc doctor` 检查主机 C 工具链识别情况，或参照[安装冒烟测试指南](docs/ops/release.md#local-installation-smoke)。即使未安装 C 工具链，也可以运行源码检查（`fairyc check`）。

### 创建、检查、测试与运行

`fairyc new` 会在不覆盖现有目录的前提下创建入门项目包（`fairy.toml`、`src/main.fy`、`tests/main.fy`、`README.md`、`.gitignore`）：

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

在安装了 Visual Studio 2022 17.11 或更高版本的 Windows AMD64 上，先运行 `fairyc prepare --all` 生成 MSVC 原生锁定信息，再运行 `fairyc build --locked` 或 `fairyc run --locked`。

生成 `fairy.lock` 后，可传入 `--locked` 强制与锁文件精确匹配（`fairyc check --locked`、`fairyc test --native --locked`、`fairyc test --locked`）。使用 `fairyc test --list --json` 查看测试标识，或使用 `--native` 将每个测试编译为独立原生二进制文件并运行。

## CLI 命令

| 命令 | 用途 |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|win32>]` | 创建控制台或 Win32 桌面入门项目包 |
| `fairyc check [--locked]` | 检查语法、类型、借用和副作用，保留原有的 `fairy.lock` |
| `fairyc lock` | 将源文件版本写入 `fairy.lock` |
| `fairyc build [--release] [--locked]` | 在 `build/` 下编译生成原生可执行文件 |
| `fairyc run [--release] [--locked] [-- <args...>]` | 构建并运行临时原生二进制文件，透传标准输入与退出码 |
| `fairyc test [--native] [--release] [--locked]` | 在语义解释器中或作为独立原生二进制运行测试 |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | 构建供 C 调用的静态库归档及生成的头文件 |
| `fairyc package [--locked] [--json]` | 构建并校验 Windows 桌面应用的未签名便携式 ZIP |
| `fairyc explain <code>` | 输出诊断代码的详细说明与修复建议 |
| `fairyc doctor` / `fairyc targets` | 检查主机 C 工具链配置与目标平台支持情况 |

*`fairyc experimental ...` 子命令为不稳定的编译器开发内部工具。短别名 `fyc` 已预留但尚未启用（不使用 `fc`）。*

## C 互操作与 Windows 桌面应用

- **C 互操作性**：使用 `extern C` 导入外部 C 函数以及调用期有界的同步非捕获回调（参见 [C 回调互操作示例](examples/c_interop_callback/README.md)），或在 Windows amd64 与 Linux GNU amd64 上通过 [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) 为 C 调用方导出标量与结构体 ABI（参见[已安装 C 调用方检查](VALIDATION.md#local-release-candidate-checks)）。
- **Windows 桌面应用**：通过 `fairyc new my-tool --uid example.my-tool --template win32` 生成独立 Win32 入门模板，再运行 `cd my-tool`, `fairyc lock`, `fairyc check --locked` 和 `fairyc package --json` 构建并验证便携式 ZIP（需 Windows x64、MSVC 和 Windows SDK）。详见 [Win32 桌面工具](tools/win32_app/README.md)、[最小 Win32 GUI 示例](examples/win32_minimal/README.md) 与 [Win32 异步任务模块](modules/win32_jobs/README.md)。

## 构建体积占用

在 [仅 Fairy 的 `2026-11-03` 快照](docs/benchmarks/fairy-20261103/README.md)（`many-modules`，16 个模块，Windows/amd64 `dev`，不含编译器与 C 工具链）中，连续 20 次源码编辑后保留的构建产物与缓存总计为 **140.5 KiB**（`143,837` 字节）。跨语言对比与测量边界请参见[基准测试方法论](docs/benchmarks/README.md)和[文件搜索 CLI 基准测试](docs/benchmarks/file-search/README.md)。

## 项目状态与文档

本仓库托管 Stage 0 Go 原型编译器及语言契约，并非自举编译器或生产级发行版。

| 主题 | 文档 |
| --- | --- |
| 架构与语言规范 | [ARCHITECTURE.md](ARCHITECTURE.md) · [语言与后端](docs/development/source-of-truth-language-and-backend.md) |
| 文档与权威索引 | [docs/README.md](docs/README.md) · [权威源索引](docs/development/source-of-truth.md) |
| CLI 契约与验证 | [稳定 CLI 契约](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| 阶段进度与原型示例 | [阶段状态](docs/development/phase-status.md) · [实现状态](docs/development/implementation-status.md) · [原型使用说明](docs/development/prototype-usage.md) |
| 贡献指南 | [CONTRIBUTING.md](CONTRIBUTING.md) |

## 问题反馈与安全

请在 [GitHub Issues](https://github.com/0disoft/fairyc/issues) 提交缺陷报告与反馈，并附上 `fairyc --release-version`（或提交哈希）、操作系统与 C 工具链版本、最小可复现示例、预期与实际行为以及编译器诊断输出。

请勿在公开 Issue 中发布凭据、机密源码或漏洞详情；安全问题请直接向维护者私下报告。

## 许可证

项目自有组件采用 [Apache-2.0](LICENSE) 许可。适用范围与第三方声明请参阅 [LICENSING.md](LICENSING.md) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
