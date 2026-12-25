---
title: 函数与控制流
description: 学习 Fairy C（语言 23）的函数声明、泛型、if 表达式、统一 for 循环与 defer。
---

弄清楚变量和运算符之后，接下来看看语言 23（与语言 22 共享名称优先语法）的函数与控制流。函数采用 `名称(参数) -> 返回类型` 格式，所有循环统一使用 `for` 关键字。

## 1. 函数

省略 `-> 返回类型` 表示函数无返回值（等同于 `void`）。

```fairyc
clamp(value: i32, minimum: i32, maximum: i32) -> i32 {
    if value < minimum { return minimum }
    if value > maximum { return maximum }
    return value
}

log_step() {
    // 无返回值的函数可以省略 return
}
```

与 Rust 不同，<strong>有返回值的函数不会隐式返回最后一行表达式</strong>，请务必显式写出 `return 值`。

### `@inline` 内联提示

非泛型辅助函数可添加 `@inline` 以允许内联展开：

```fairyc
@inline
export combine(a: i32, b: i32) -> i32 {
    return a + b
}
```

## 2. 泛型函数（`[T]`）

函数可在名称后声明 `[T]` 类型参数，并在调用处用 `@[i32]` 指定具体类型实参：

```fairyc
pick_first[T](first: T, second: T) -> T {
    return first
}

demo_generic() -> i32 {
    return pick_first@[i32](77, 0)
}
```

- 类型实参在编译期进行特化。
- 语言 23/22 还支持泛型 `struct Box[T]`、`resource Box[T]` 以及常量维度参数（`[const N: usize]`）。
- 说明：语言 20/21 中的受限 `fn i32(i32)` 值捕获闭包尚未完整覆盖到名称优先语法范围。

## 3. 作为表达式的 `if / else`

名称优先语法（语言 22+）中 `if` 条件的圆括号可以省略。只要每个分支都以值表达式结尾，`if` 自身就可以求值为一个结果：

```fairyc
score: i32 = 85
grade: i32 = if score >= 90 {
    1
} else if score >= 80 {
    2
} else {
    3
}
```

所有分支必须返回完全相同的类型。

## 4. 统一的 `for` 循环

语言 23/22 统一使用 `for` 表达条件循环、半开区间循环以及集合迭代：

```fairyc
// 条件循环（替代 while）
var n: i32 = 0
for n < 5 {
    n += 1
}

// 半开区间循环（0 <= i < 10，i 的类型为 usize）
var sum: usize = 0
for i in 0..10 {
    if i == 3 { continue }
    if i == 8 { break }
    sum += i
}

// 数组或视图遍历（复制每个元素）
items: [4]i32 = [10, 20, 30, 40]
var total: i32 = 0
for item in items {
    total += item
}
```

- 区间循环按从左到右顺序对两个 `usize` 边界各求值一次。
- 无条件死循环写成 `for { ... }`。
- 集合遍历要求目标为具名的可索引数组或 `view`，并会复制当前元素。

## 5. `assert`、`defer` 与 `source_location()`

- <strong>`assert(cond)`</strong>：当 `cond` 为 `false` 时立即触发陷阱中止。
- <strong>`defer call(...)`</strong>：在离开当前代码块之前（早于隐式资源 `drop` 和 `region` 重置）调用指定的无返回值函数；标量参数在注册时求值。
- <strong>`source_location()`</strong>：内置零参数内建函数，以 `view str` 返回 `"path:line:col@offset"`。

---

- 上一章：[变量、类型与运算符](../basics/)
- 下一章：[结构体、枚举与 Switch](../structs-enums-and-errors/)
