---
title: C 互操作与 Win32 桌面应用
description: 使用 @repr(C)、extern C 所有权契约与 C 绑定校验工具调用 C API，并了解 win32_minimal 与 win32_hash 示例。
---

当你需要复用现有 C 库或直接调用 Windows Win32 API 时，Fairy C 提供了显式的 C 布局与外部函数原语（以下示例使用与语言 22 共享的名称优先语言 23 语法）。

## 1. C 互操作的三个核心要素

### `@repr(C)`：固定结构体内存布局
通常编译器可以自由重排结构体字段。跨 C 边界传递结构体时，请添加 `@repr(C)` 以确保布局与对齐方式与 C 一致：

```fairyc
@repr(C)
export struct Observation {
    phase: u32
    error: u32
    exists: u32
}
```

### `extern C` 所有权契约与 `unsafe { ... }`
声明外部 C 函数时使用 `extern C`，在语言 22 中需为每个裸指针参数标注 `borrow`、`consume`、`retain` 或 `out owned`（或标记 `@ffi_unchecked`）。将 `unsafe` 调用封装进 `resource` 的 `drop` 块，可让外部 Fairy C 代码保持安全：

```fairyc
@effects(filesystem)
extern C hash_writer_drop(context: consume *void)

@effects(filesystem)
export resource Writer {
    handle: *void
    drop {
        unsafe { hash_writer_drop(self.handle) }
    }
}
```

当 C 导出符号名与 Fairy C 函数名不同时，使用 `@link_name("c_symbol")` 指定真实链接符号：

```fairyc
@link_name("strlen")
extern C c_strlen(text: borrow *const u8) -> usize
```

### 头文件检查与多资源所有权示例
仓库提供了三个 C 资源清理示例：
- `examples/sqlite_resource`（含语言 22 版本 `examples/sqlite_resource/language22`）
- `examples/zlib_resource`
- `examples/libpng_resource`（`v2.93.0` 新增，用于验证多资源所有权）

可以使用以下命令检查头文件并校验绑定契约：

```sh
fairyc bind native/png_adapter.h --suggest-contracts
fairyc ffi-check image --header native/png_adapter.h --ownership-report --strict
fairyc bind native/png_adapter.h --review --compare-header baseline.h
```

## 2. Win32 桥接配置（`fairy.windows.json`）

桌面示例使用 `fairy.windows.json`（`fairyc.windows-build/v1`）配置需要链接的 C 桥接源码、`.rc` 资源和 Windows 系统库：

```json
{
  "schema": "fairyc.windows-build/v1",
  "subsystem": "windows",
  "libraries": ["user32.lib", "gdi32.lib", "imm32.lib"],
  "sources": ["native/window.c", "native/ime.c"],
  "resources": ["native/app.rc"]
}
```

## 3. 示例 1：`examples/win32_minimal`

一个将平台胶水代码与业务交互拆分开的最小 Win32 GUI 示例：

- <strong>C 桥接层（`native/window.c`、`native/ime.c`）</strong>：窗口创建、Win32 消息循环、输入法组合与 DPI/字体 API。
- <strong>Fairy C（`src/main.fy`）</strong>：按 DPI 缩放的控件布局（`on_size`、`on_dpi`）、键盘与 Tab 处理（`on_key`、`on_tab`）以及文本处理（`on_click`）。

```powershell
cd examples/win32_minimal
fairyc build --release
.\build\win32-minimal.exe
```

在 `windows-gui-slim-20261111` 的发行包装测量记录中（移除了可选的管道/冒烟测试辅助代码，保留静态 CRT 与 Windows DLL 导入），Windows x64 MSVC 发行版可执行文件在 Go CLI 下为 `121,344` 字节，在 Authored CLI 下为 `123,904` 字节（`121 KiB`）。

## 4. 示例 2：`examples/win32_hash`（Fairy Hash）

这是一个结合桌面界面与 `--hash <file> [report]` CLI 模式的 SHA-256 完整性工具，综合使用了 `std.fs`、`std.bytes`、`std.process`、`std.io` 和 `@effects(console, filesystem, clock)`，并搭配精简 C 桥接层（`native/window.c`、`native/reader.c`、`native/writer.c`）。

```powershell
cd examples/win32_hash
fairyc build --release
.\build\win32-hash.exe --hash path\to\file
```

在 `2026-11-13` 的 Windows x64 锁定发行构建（`--locked --release`，内嵌 9 种尺寸的 `.ico`、`VERSIONINFO` 和 Common Controls v6 清单）中，`FairyHash.exe` 体积为 `196,096` 字节（`191.5 KiB`；加入图标与版本资源前为 `188,416` 字节）。

> 以上 `121 KiB`、`191.5 KiB` 数值仅针对上述特定 Windows x64 MSVC 发行构建与静态 CRT 配置，并非对所有 Fairy C 程序的统一体积保证。

## 5. Win32 应用端到端流程（`new --template win32` → `package`）

你可以生成 Win32 桌面项目脚手架、配置图标与版本元数据、构建发布版可执行文件，并打包为未签名的便携式 ZIP。（当前 Win32 模板生成 `fairyc-language/21` 项目，构建与打包桌面资源需要 Windows x64、MSVC 和 Windows SDK。）

请保留生成的语言版本设置。语言版本 23 需要验证文件任务的资源释放和窗口句柄的所有权。只修改清单会导致 `fairyc check` 失败。

1. <strong>创建 Win32 项目</strong>：生成 `fairy.toml`、`app.toml`、`fairy.windows.json`、`native/app.ico`、`native/app.rc` 以及初始源码与测试。

   ```powershell
   fairyc new my-tool --uid example.my-tool --template win32
   cd my-tool
   ```

2. <strong>配置图标、品牌信息与版本</strong>：
   - <strong>图标与应用信息（`app.toml`）</strong>：编辑 `product_name`、`company_name`、`description`、`executable_name` 和 `icon = "native/app.ico"`（相对项目的 `.ico` 路径）。
   - <strong>版本（`fairy.toml`）</strong>：设置 `[package] version = "0.1.0"`，该值会写入 `VERSIONINFO` 与便携压缩包元数据。

   ```toml
   [app]
   product_name = "My Tool"
   company_name = "Example Co"
   description = "My Tool desktop utility"
   executable_name = "my-tool.exe"
   package_name = "my-tool"
   assembly_name = "example.my-tool"
   icon = "native/app.ico"
   ```

3. <strong>锁定、检查、测试并构建发布版</strong>：

   ```powershell
   fairyc lock
   fairyc check --locked
   fairyc test --locked --file tests/domain.fy
   fairyc prepare --all
   fairyc build --locked --release
   ```

4. <strong>生成并校验便携式 ZIP（`package`）</strong>：在 `dist/` 下输出未签名本地归档与校验报告。

   ```powershell
   fairyc package --locked --json
   ```
