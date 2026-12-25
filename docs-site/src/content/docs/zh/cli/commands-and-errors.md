---
title: CLI 用法与常见错误
description: fairyc v4.38.0 常用命令速查、退出码含义与常见编译错误修复方法。
---

这里整理了日常开发中最常用的稳定 `fairyc` CLI 命令，以及遇到编译错误时的快速排查方式。

## 常用命令

| 命令 | 适用场景 |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | 创建控制台（默认 `v3` / 语言 23，可选 `v4` 为语言 24，语言 22 使用 `v2`，语言 21 使用 `v1`）或 Win32 桌面项目 |
| `fairyc check [--locked] [--cache]` | 快速检查语法、类型、借用与副作用，不修改 `fairy.lock` |
| `fairyc effects --json [--trace]` | 查看语言 24 执行契约开销（`alloc`、`wait`、`device`、`submit`）与 `E7103` 追踪 |
| `fairyc lock [--native]` | 显式将源码及可选的原生输入记录到 `fairy.lock` |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | 在 Linux AMD64 GCC 与 Windows AMD64 MSVC 上准备原生或 Linux 宿主库锁 |
| `fairyc build [--release] [--locked] [--cache] [--explain-cache[=v2]]` | 在 `build/` 下生成原生可执行文件（`--release` 启用优化） |
| `fairyc run [--release] [--locked] [-- <args...>]` | 编译并立即运行临时原生二进制（透传 stdin 与参数） |
| `fairyc test [--native] [--release] [--locked]` | 在解释器或独立原生二进制（`--native`）中运行 `tests/` |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | 检查格式或预览自动修复 |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | 检查 C 头文件、校验目标感知 ABI 绑定并建议句柄契约 |
| `fairyc ffi-check <module> --header <header>` / `fairyc ffi-wrap <module> [--results]` | 检查 C 适配器声明与所有权报告，或生成 C11 辅助函数 |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | 构建供 C 调用的静态库归档及生成头文件（Linux GNU AMD64 宿主库使用 `--host-library --locked [--release] --output <build/library.so>`） |
| `fairyc package [--locked] [--json]` | 构建发布版 Win32 桌面项目并在 `dist/` 下校验未签名本地 ZIP |
| `fairyc ownership-diff --contracts <dir> [cand]` / `--callers` / `<before> <after>` | 审查语言 23 `v7` 契约、调用方兼容性或工作区差异 |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | 预览并应用经审阅的语言 24 迁移（亦支持 `--from 2 --to 3` 与 `--plan`） |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `package-bundle --v2 [--mixed-modules]` | 检查分发/复用报告，或交换已验证的包与混合模块归档 |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | 构建实验性浏览器 Wasm 库（含 `--plan --frame-contract --frame-buffer-v2`）、TypeScript 绑定与链接缓存 |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | 离线查看内置语言 23 元数据与独立示例程序 |
| `fairyc doctor [--workspace --json]` / `fairyc targets` | 检查宿主 C 工具链、缓存、离线就绪状态与目标支持情况 |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | 查看诊断代码说明或追踪所有权路径 |

日常项目请使用上述稳定命令；`fairyc experimental ...` 子命令仅供编译器内部开发使用。

## 退出码速查

- <strong>`0`</strong>：成功（`run` 会在未触发陷阱时透传 `main()` 的返回码）
- <strong>`2`</strong>：命令行参数或选项错误
- <strong>`3`</strong>：`.fy` 源码或清单存在编译错误
- <strong>`5`</strong>：运行时陷阱（整数溢出、除零、`assert` 失败）
- <strong>`6`</strong>：未找到宿主机 C 编译器/链接器或链接失败
- <strong>`7`</strong>：`fairy.toml` 与 `fairy.lock` 不一致（请运行 `fairyc lock` 或 `fairyc prepare --all`）

## 常见错误与修复方法

遇到诊断代码时可以运行 `fairyc explain <CODE>` 查看详细说明。常见错误如下：

1. <strong>`E1001`（变量未初始化）</strong>：必须提供初始值，例如写成 `var count: i32 = 0`。
2. <strong>`E1006` / `E0009`（类型混用或链式比较）</strong>：避免直接混用 `usize` 与 `i32`；将 `0 < x < 10` 改写为 `(0 < x) && (x < 10)`。
3. <strong>`E1101`（移动后继续使用）</strong>：通过 `move` 移交 `resource` 后不能再次使用原变量；若调用方仍需访问，请改为 `view` 或 `edit` 借用。
4. <strong>`E2101`（借用冲突）</strong>：在 `view` 借用后续仍被使用期间修改或移动了原变量；请等借用使用完毕后再修改。
5. <strong>`E4101`（忽略 `result` 返回值）</strong>：必须使用 `switch`、`try`、`catch` 或显式 `discard` 处理 `result`。
6. <strong>`E7102`（缺少 `@effects(...)`）</strong>：在调用方函数上补全被调函数所需的副作用（例如 `console` 或 `filesystem`）。
7. <strong>`E7103`（语言 24 执行契约违规）</strong>：`[execution]` 入口触达了不允许的开销（`alloc`、`wait`、`device`、`submit`）或未知操作；请运行 `fairyc effects --json --trace` 定位调用或清理路径。
