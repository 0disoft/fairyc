---
title: 数组、切片与视图
description: 学习 Fairy C（语言 23）的定长数组 [N]T、切片视图 view []T / edit []T、范围切片以及 str/[]u8/CStr 区别。
---

系统编程经常处理连续内存块。Fairy C 将<strong>定长数组</strong>（长度在编译期确定）与<strong>切片视图</strong>（不复制内存地借用一段区间）明确区分开来。

## 1. 定长数组（`[N]T`）

名称优先语法（语言 22+）中数组类型写作 `[长度]元素类型`（Stage 0 支持 `1` 到 `4096` 的长度）：

```fairyc
scores: [3]i32 = [10, 20, 30]
var buffer: [16]u8 = [0 repeat 16]   // 用 0 重复填充 16 次

len: usize = scores.len              // 3 (usize)
first: i32 = scores[0]
buffer[1] = 65                       // buffer 为 var，因此可修改
buffer[1] += 1                       // 66
```

- <strong>索引类型为 `usize`</strong>：字面量 `0` 在索引位置自动匹配 `usize`。
- <strong>始终执行边界检查</strong>：访问 `>= len` 的下标会立即触发 `bounds` 陷阱。

非 `@repr(C)` 结构体还可以内嵌定长数组字段：

```fairyc
struct Packet {
    bytes: [8]u8
    length: usize
}
```

## 2. 切片视图（`view []T`、`edit []T`）

按值传递整个定长数组会复制所有元素。只想原地读取或修改时，可以借用切片视图：

```fairyc
first_byte(data: view []u8) -> u8 {
    if data.is_empty { return 0 }
    return data[0]
}

clear_head(data: edit []u8) {
    if data.len > 0 {
        data[0] = 0
    }
}

demo() -> u8 {
    var data: [4]u8 = [70, 97, 105, 114]
    clear_head(edit data)
    return first_byte(view data)
}
```

- <strong>`view []T`</strong>：只读视图，支持 `.len`、`.is_empty` 与受检的 `data[index]` 读取。
- <strong>`edit []T`</strong>：独占可变视图，底层存储为 `var` 时允许写入元素。

### 范围切片（`arr[start..end]`）

可以使用半开区间 `start..end` 对 `view []u8` 或具名数组截取子范围：

```fairyc
full: view []u8 = b"Fairy C"
head: view []u8 = full[0..5]   // b"Fairy"
tail: view []u8 = full[6..]    // b"C"
all: view []u8 = full[..]      // 整个视图
```

非法区间（`start > end` 或 `end > len`）会立即触发 `bounds` 陷阱。

## 3. 字符串与字节字面量对比

| 字面量 | 类型 | 用途 |
| --- | --- | --- |
| `"Fairy"` | `view str` | 已校验 UTF-8 文本视图，提供字节长度 `.len` 与 `.is_empty` |
| `b"Fairy\xff"` | `view []u8` | 原始字节切片，支持索引 `b[0]` 与切片 `b[1..3]` |
| `c"Fairy"` | `view CStr` | 保证以 `\0` 结尾，适合直接传给 C API |

`view str` 禁止直接通过 `s[0]` 按字节索引，以免破坏 UTF-8 边界。若需按字节操作，请使用 `text.as_bytes(s)`（`use std.text`）显式转换。

---

- 上一章：[结构体、枚举与 Switch](../structs-enums-and-errors/)
- 下一章：[所有权、借用与资源](../memory-and-resources/)
