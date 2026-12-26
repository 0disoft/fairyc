---
title: 简介
description: 了解 Fairy C 的设计动机、语言 23（以及可选语言 24）的核心思路，以及它与 Brownie C 的区别。
---

使用 C 语言能直接掌控内存和操作系统 API，但也很容易忘记调用 `free()`、访问已释放的数据，或者让整数在溢出时静默回绕。

Fairy C 是一门实验性系统编程语言，它在不引入垃圾回收（GC）的情况下保留了接近 C 的原生执行模型，同时让编译器提前拦截所有权、借用与算术错误。

## 语言的核心思路（语言 23 / 可选 24）

- <strong>资源自行负责清理</strong>：持有句柄或缓冲区的类型可以声明为 `resource` 并附带 `drop { ... }` 代码块。存活资源离开作用域时，编译器会自动安排清理。
- <strong>移动与借用（`view` 和 `edit`）</strong>：通过 `move` 显式转移所有权，或以只读（`view T`）/ 独占可变（`edit T`）借用方式临时访问，编译期会检查是否存在重叠冲突。
- <strong>受检整数算术</strong>：整数溢出与除零会触发陷阱（trap）而不会静默回绕。
- <strong>显式错误与 `@effects(...)` 标签</strong>：可能失败的函数声明 `-> T fails E` 并使用 `try`/`catch`；接触控制台、文件系统、时钟或网络的函数会在 `@effects(...)` 中列出这些副作用。可选语言 24（`--template v4`）还新增了 `[execution]` 契约以及 `alloc`、`wait`、`device`、`submit` 开销上界，可通过 `fairyc effects --json` 检查。
- <strong>直接 C 互操作</strong>：`@repr(C)` 结构体与 `extern C` 声明（带显式指针所有权契约）可直接调用现有 C 库和 Win32 API。

## 目前适合哪些场景？

Fairy C 适合编写小型原生 CLI 工具、C ABI 封装层以及轻量的 Win32 桌面小工具。

由于当前编译器是 <strong>Stage 0 原型（`v4.43.0`）</strong>，请优先使用稳定工作区命令（`new`、`check`、`lock`、`prepare`、`effects`、`build`、`run`、`test`、`bind`、`ffi-check`、`build-lib`、`migrate`、`explain`、`doctor`、`targets`），将 `fairyc experimental ...` 视为编译器内部开发工具。正式目标规范一致性（`fairyc targets` 目前显示 `supported: no`）和完整的标准库仍在完善中。

## 与 C++ 和 Rust 相比有何不同？

- <strong>与 C++ 相比</strong>：Fairy C 去掉了 `#include` 头文件、预处理器宏、异常、类继承和运算符重载。它使用基于文件路径的 `use` 导入、`fails`/`try`/`catch` 错误处理、显式 `resource drop` 块、编译期 `view`/`edit` 借用检查，以及受检整数和边界算术。
- <strong>与 Rust 相比</strong>：Fairy C 的语法范围更小、更贴近 C，通过宿主 C11 工具链（以及部分 Linux 目标的 LLVM 后端）编译。当前 Stage 0 没有 trait、宏、`async` 或用户代码中的 `'a` 显式生命周期标注；它用普通可复制 `struct` 与带 `drop { ... }` 块的独占 `resource` 分离责任，并用 `@effects(...)` 追踪 I/O 能力。
- <strong>成熟度</strong>：与拥有成熟生产生态的 C++ 和 Rust 不同，Fairy C 仍处于实验性 <strong>Stage 0 原型</strong>阶段，标准库和目标范围仍较精简。

## Fairy C 与 Brownie C 对比

| 维度 | Fairy C（`.fy`） | Brownie C（`.brc`） |
| --- | --- | --- |
| 用途 | 独立原生程序与库 | 嵌入宿主内部的规则与字节检查 |
| 执行方式 | 通过 C11 或部分 Linux LLVM 后端编译为原生可执行文件 | 在受限的字节码虚拟机中运行 |
| OS 与 C 访问 | 直接 `extern C` 与标准库 I/O | 无法发起任意 C 调用、文件或网络访问 |
| 资源预算 | 普通原生操作系统执行 | 受指令 `--fuel` 预算限制 |
