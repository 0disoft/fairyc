---
title: 模块、包与 std
description: 学习 Fairy C（语言 23）的路径模块、use 导入、export 可见性、fairy.toml 工作区以及 SDK 2.2.0 标准模块。
---

当代码拆分为多个文件或引入其他库时，就会用到 Fairy C 的模块与包系统。这里没有头文件（`#include`）或 C 预处理器宏。

## 1. 文件路径即模块名

名称优先语法（语言 22+）省略了显式的 `module` 声明。`source = "src"` 下的文件路径直接决定模块名（`src/app/math.fy` → `app.math`）：

```fairyc
export add(a: i32, b: i32) -> i32 {
    return a + b
}
```

只有标记了 `export` 的项才对其他模块可见。

## 2. `use` 导入

`use` 语句位于文件顶部。省略 `as 别名` 时，路径的最后一段作为默认别名（`use std.io` → `io`）。`mem`、`mmio`、`cpu`、`simd`、`atomic` 为保留别名。

```fairyc
use app.math as math
use std.io

@effects(console)
main() -> i32 {
    v := math.add(70, 7)
    _ := io.write_i32(v) catch err {
        return 1
    }
    return 0
}
```

不允许通配符导入或循环模块依赖。

## 3. `fairy.toml`、工作区与 `fairy.lock`

在 `fairy.toml` 中定义包信息与直接依赖：

```toml
schema = "fairyc.manifest/v1"

[package]
uid = "example.my-app"
name = "my-app"
version = "0.1.0"
language = "fairyc-language/23"
source = "src"

[workspace]
members = ["libs/answer"]

[dependencies.answer]
path = "libs/answer"
version = "0.1.0"
features = []
```

- 根目录 `[workspace]` 允许统一管理多个包（参考 `examples/workspace_quickstart`）。
- `fairyc check` 不会修改 `fairy.lock`。请显式运行 <strong>`fairyc lock`</strong> 生成或更新锁文件，再使用 `--locked` 校验一致性。
- 在 Linux AMD64 GCC 和 Windows AMD64 MSVC 上执行锁定的原生 `build`/`run` 前，请先运行 `fairyc prepare --all`。
- 需要额外链接选项的 Windows 目标需配合 `fairy.windows.json`。

## 4. 内置 `std.*` 模块（SDK `2.2.0`）

语言 23（`SDK 2.2.0`）内置了以下名称优先模块：

| 模块 | 用途 | 代表函数 / 类型 |
| --- | --- | --- |
| `std.io` | 控制台 I/O（`@effects(console)`） | `write`、`write_i32`、`write_i64`、`write_u32`、`write_bytes`、`write_stderr` |
| `std.text` | UTF-8 字符串与 `CString` 辅助 | `validate_utf8`、`copy`、`append`、`as_bytes`、`from_buffer`、`into_buffer` |
| `std.bytes` | 字节 `Buffer` 与切片辅助 | `empty`、`with_capacity`、`copy`、`len`、`equal`、`compare`、`decode_lower_hex` |
| `std.fs` | 文件系统操作（`@effects(filesystem)`） | `open_read_utf8`、`create_truncate_utf8`、`File`、`FileError` |
| `std.num` | 受检解析与窄化转换 | `parse_i64_decimal`、`format_i64_decimal`、`u8_from_i64`、`usize_from_i64`、`i64_from_usize` |
| `std.process` | 进程参数 | `arg_count`、`arg` |
| `std.alloc` | 显式 arena 分配器接口 | `Arena`、`create`、`error_status` |

SDK `2.2.0` 中的按需导入可选模块包括 `std.vec`、`std.json`、`std.allocator`、`std.memory`、`std.search`、`std.numeric`、`std.simd`、`std.matcher`、`std.scratch` 和 `std.engine`。

---

- 上一章：[所有权、借用与资源](../memory-and-resources/)
- 下一章：[C 互操作与 Win32](../../examples/c-interop-and-win32/)
