---
title: Fairy C
description: 具备显式资源管理、借用检查与 C 互操作能力的实验性原生系统编程语言。
---

Fairy C 是一门实验性系统编程语言，旨在构建像 C 一样小巧快速的原生可执行文件，同时在编译期拦截资源泄漏、悬垂借用和整数溢出等常见问题。

当前的 `fairyc` 编译器（`v4.43.0`）是用 Go 编写的 Stage 0 原型，会将 `.fy` 包通过 C11 后端（以及面向部分 Linux 目标的 LLVM 原生后端、实验性 `wasm32-unknown-emscripten` 浏览器库目标）交给系统 C 工具链（Windows 上为 MSVC + Windows SDK，Linux 上为 GCC/Clang）编译。新建控制台项目默认采用 **`fairyc-language/23`（SDK `2.2.0`）**，可通过 `--template v4` 启用可选的 **`fairyc-language/24`** 执行契约。

**`v4.43.0` 仅覆盖编译器与 LSP。** 独立操作员验证尚未完成，Brownie 过渡评审仍处于暂停状态。

> <strong>警告</strong>：在 `v7.7.0` 发布之前，不建议将 Fairy C 用于重要项目。`v7.0.0` 发布后，之前的所有版本及其下游依赖将被移除。

## 从哪里开始？

- <strong>快速入门</strong>：[简介](./start/introduction/) · [安装与环境配置](./start/installation/) · [第一个程序](./start/first-program/)
- <strong>学习语言</strong>：[变量、类型与运算符](./language/basics/) · [函数与控制流](./language/control-flow-and-functions/) · [结构体、枚举与 Switch](./language/structs-enums-and-errors/) · [数组、切片与视图](./language/arrays-and-slices/) · [所有权、借用与资源](./language/memory-and-resources/) · [模块、包与 std](./language/modules-and-projects/)
- <strong>示例</strong>：[C 互操作与 Win32 桌面应用](./examples/c-interop-and-win32/)
- <strong>CLI 与支持状态</strong>：[CLI 用法与常见错误](./cli/commands-and-errors/) · [当前支持范围与限制](./support/status-and-limits/)

## Fairy C 与 Brownie C 的区别

<strong>Fairy C</strong> 用于编写独立的原生可执行文件与 C/OS 库，而 <strong>Brownie C</strong> 是一门独立的内嵌规则与字节转换语言，运行在受限的虚拟机中。Brownie C 自身的编译器与虚拟机正是用 Fairy C 编写的。
