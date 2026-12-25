---
title: 所有权、借用与资源
description: 理解 Fairy C（语言 23）中的 Copy 与 move、view/edit 借用、resource drop 块、region 内存区域、@effects 以及 unsafe 指针。
---

本章介绍 Fairy C 最核心的设计理念：在编译期防止释放后使用（use-after-free）与遗漏清理调用，同时在调用操作系统或 C API 时仍允许显式进入 `unsafe`。

## 1. Copy 与 `move`

小型惰性值（`i32`、`bool`、普通 `struct`）在赋值或传参时会自动复制。

声明为 `resource` 的值代表唯一所有权（例如打开的文件句柄或已分配的缓冲区）。在名称优先语法（语言 22+）中，传递具名资源时需显式写出 `move 名称` 以转移所有权；转移后继续使用原变量会被编译器拒绝（`E1101`）。

## 2. 使用 `view` 和 `edit` 进行借用

如果想让其他函数读取或修改数据而不移交所有权，可以使用借用：

- <strong>`view T`（共享借用）</strong>：允许多个只读借用同时存在。
- <strong>`edit T`（独占借用）</strong>：同一时间只能有一个活跃的可变借用。

```fairyc
read_num(n: view i32) -> i32 {
    return *n
}

add_ten(n: edit i32) {
    *n += 10
}

main() -> i32 {
    var score: i32 = 67
    add_ten(edit score)
    return read_num(view score)   // 77
}
```

通过 `*n` 读取或修改标量借用。返回借用的函数必须通过 `from 参数名` 声明返回值的来源——返回局部变量借用会被拒绝，从而防止悬垂指针。

## 3. 自动清理：`resource` 与 `drop`

无需在每条提前 `return` 路径上手动配对 `CreateFile` 或 `malloc`，只需在 `resource` 中编写一个 `drop { ... }` 代码块（接收者为 `self`）：

```fairyc
resource Buffer {
    data: *u8

    drop {
        // 离开作用域、break、continue 或 return 时自动执行
    }
}
```

- 资源字段在定义模块外保持私有，可将原始句柄封装在安全接口之后。
- 如果清理逻辑本身具有副作用，需在资源声明上标注 `@effects(...)`；持有该资源的调用方也必须声明相应副作用（`E7102`）。
- 依赖其他资源的子资源可使用 `@depends_on(a, b)`，确保其在所有者之前释放。

## 4. `region`：批量内存区域作用域

当需要分配大量生命周期相同的临时缓冲区时，可以使用 `region` 代码块：

```fairyc
use std.alloc

use_scratch(arena: alloc.Arena) -> i32 {
    var mutable_arena := move arena
    region scratch in edit mutable_arena {
        // scratch 内的临时分配会在离开代码块时一并重置
    }
    return 0
}
```

## 5. `@effects(...)`：显式外部权限

接触外部 I/O 或宿主资源的函数必须声明 `@effects(...)`：

```fairyc
@effects(console)
greet() {
    // 允许调用控制台相关函数
}
```

常见副作用包括 `console`、`filesystem`、`environment`、`process`、`network`、`clock` 与 `random`。调用带 `@effects(...)` 的函数——或释放 `drop` 需要副作用的资源——都必须在调用方声明这些副作用（`E7102`）。可选语言 24（`--template v4`）新增四项开销上界（`alloc`、`wait`、`device`、`submit`）和 `[execution]` 入口配置（`frame.update`、`frame.submit`、`kernel.irq`），通过 `fairyc effects --json --trace` 检查（`E7103`）。

## 6. `unsafe` 与原始指针（`*T` / `*const T`）

调用 Win32 或 C 函数（`extern C`）时，请使用 `*T`、`*const T` 以及 `unsafe` 函数或 `unsafe { ... }` 块：

```fairyc
extern C c_free(p: consume *void)
```

- 语言 22+ 的 `extern C` 声明要求为每个原始指针参数标注所有权契约（`borrow`、`consume`、`retain`、`out owned`）或标记 `@ffi_unchecked`。语言 23 还增加了 `@ffi_release` 以收紧公开 C 所有权边界。
- `unsafe` 仅解锁原始指针转换、解引用与外部调用，<strong>不会</strong>绕过 `@effects(...)` 检查。
- `null` 字面量仅可用于初始化或比较（`p == null`、`p != null`）原始指针，绝不能用于安全的 `view T` 或 `edit T`。

---

- 上一章：[数组、切片与视图](../arrays-and-slices/)
- 下一章：[模块、包与 std](../modules-and-projects/)
