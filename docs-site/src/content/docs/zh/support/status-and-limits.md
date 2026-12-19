---
title: 当前支持范围与限制
description: 了解 Stage 0 Fairy C（v2.95.0）目前已支持的功能、尚未完成的部分，以及 fairyc targets 输出的含义。
---

Fairy C 目前是一个活跃开发中的 <strong>Stage 0 编译器原型</strong>。了解当前已经可用的功能与仍在开发中的部分，有助于建立合理的预期。

> <strong>验证基线</strong>：`2026-12-19` · `v2.95.0` · 提交 [`abaea5ae`](https://github.com/0disoft/fairyc/commit/abaea5ae)

## 目前已支持的功能

- 适用于 <strong>Linux GNU AMD64</strong> 与 <strong>Windows AMD64</strong> 的未签名预编译 `fairyc`、`fairyc-lsp` 发布包，以及独立的 Apple Silicon（`macOS ARM64`）开发预览
- 包管理、本地 `[workspace]` 路径依赖、显式锁定（`fairy.toml`、`fairy.lock`、`fairyc lock`）以及在 Linux AMD64 GCC 和 Windows AMD64 MSVC（Visual Studio 2022 17.11+）上准备原生构建锁（`fairyc prepare --all`）
- Windows AMD64 MSVC 已验证镜像复用、Linux AMD64 GCC 锁定目标文件复用以及通过 `fairyc check --locked --cache` 实现的 MIR 复用
- C11 后端以及面向部分 Linux 目标的 LLVM 原生后端（可通过 `fairyc capabilities --matrix --json` 查看固定宽度向量支持）
- 带自动清理的 `resource` 所有权（语言 22 使用 `drop`，语言 20/21 使用 `cleanup`）、编译期借用检查（语言 22 使用 `view`/`edit`，语言 20/21 使用 `ref`/`ref mut`）、切片视图、依赖生命周期（`@depends_on`）以及 `@effects(...)`
- 受检整数算术与显式错误处理（语言 22 使用 `T fails E` / `try` / `catch`；语言 20/21 使用 `Option<T>` / `Result<T, E>` / `?`）
- 目标感知的 C ABI 互操作（`@repr(C)`、`extern C`、同步 C 回调、`fairyc bind --review | --suggest-contracts | --compare-header`、`ffi-check`、`ffi-wrap`、`build-lib` 以及 SQLite/zlib/libpng/Win32 示例）
- 内置 Stage 0 SDK（`fairyc-language/22` 默认 `2.2.0`；`fairyc-language/21` 默认 `2.0.0`）以及离线参考命令（`fairyc language --json`、`fairyc examples --list`）

在 Windows 上配合 MSVC + Windows SDK，或在 Linux 上配合 GCC/Clang，你可以在上述范围内构建并运行控制台工具、C 互操作库和 Win32 示例。需要注意的是，由于正式的目标规范一致性和完整的标准库覆盖尚未完成，`fairyc targets` 目前对 `x86_64-windows-msvc` 和 `x86_64-linux-gnu` 都会输出 `supported: no`。

## 当前限制

- <strong>尚非完整的通用工具链</strong>：目前不承诺全平台覆盖、任意 C++ 兼容性或通用性能保证。
- <strong>标准库尚不完整</strong>：暂不包含异步运行时、HTTP 客户端/服务端以及跨平台 GUI 工具包。
- <strong>无远程包注册中心</strong>：目前没有公共注册中心，仅支持本地路径依赖与离线签名包归档（`fairyc package-bundle`）。
- <strong>语言特性限制</strong>：泛型仅限于受约束的标量/模板用法，返回借用的回调/闭包受到限制（`E2104`、`E5104`），且 `f32`/`f64` 目前主要用于 `@repr(C)` C 布局及部分向量/内核特性。
