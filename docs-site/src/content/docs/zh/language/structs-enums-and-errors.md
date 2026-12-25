---
title: 结构体、枚举与 Switch
description: 学习 Fairy C（语言 23）的 struct、enum、穷举式 switch 匹配、result[T, E] 以及 fails/try/catch 错误处理。
---

当程序规模超过几个整数变量时，你会希望把相关字段组织在一起，并清晰地对多种结果建模。Fairy C 通过 `struct`、`enum`、穷举式 `switch` 以及 `result[T, E]` / `fails` / `try` 来实现这一点。

## 1. 结构体（`struct`）

使用 `struct` 定义普通记录类型。若需在定义模块之外访问类型或字段，请在前面加上 `export`：

```fairyc
export struct Point {
    export x: i32
    export y: i32
}

demo() -> i32 {
    p := Point { x: 10, y: 32 }
    return p.x + p.y
}
```

构造结构体时请按声明顺序以 `字段: 值` 形式提供所有字段。

## 2. 枚举与 C 兼容枚举

使用 `enum` 表示互斥变体，变体可携带具名惰性负载字段：

```fairyc
enum ParseError {
    Empty
    InvalidByte {
        offset: u8
        byte: u8
    }
}
```

当上下文已确定目标类型时，可以直接用点号开头构造变体：`.Empty` 或 `.InvalidByte { offset: 2, byte: 255 }`。

用于 `@repr(C)` 记录中的纯 C 布局整数枚举，请标注底层 C 整数类型：

```fairyc
@repr(c.uint)
enum Status {
    Ready
    Busy
}
```

## 3. 穷举式 `switch` 匹配

`switch` 要求显式覆盖所有变体，不存在 C 语言风格的隐式贯穿（fallthrough）。

```fairyc
code_of(err: ParseError) -> i32 {
    return switch (err) {
        case .Empty: { 1 }
        case .InvalidByte { offset: pos, byte: _ }: {
            (pos as i32) + 10
        }
    }
}
```

- 每个 `case` 都必须包含 `{ ... }` 代码块。
- 未使用的字段可用 `_` 忽略，末尾表达式可作为整个 `switch` 的返回值。

## 4. `result[T, E]`、`fails`、`try` 与 `catch`

在名称优先语法（语言 22+）中，可能失败的函数在签名上声明 `-> T fails E`。函数体内的 `return 值` 会构造 `.ok(值)`，`fail 错误` 会构造 `.err(错误)`：

```fairyc
add_one(input: result[i32, ParseError]) -> i32 fails ParseError {
    n := try input
    return n + 1
}
```

- <strong>`try expr`</strong>：若为 `.err(...)` 则立即向上返回错误，否则取出 `.ok(...)` 中的值。
- <strong>`catch err { ... }`</strong>：可在绑定初始化中直接处理错误（`v := fallible() catch err { return 1 }`），表达式只求值一次。
- <strong>`option[T]`</strong>：用于表示可选值，变体为 `.some(value)` 或 `.none`。

### 使用 `discard` 显式忽略结果

忽略 `result` 返回值会触发编译错误（`E4101`）。如果确实有意丢弃（或忽略标记了 `@must_use` 的返回值），请使用 `discard` 显式声明：

```fairyc
discard add_one(.err(.Empty))
```

---

- 上一章：[函数与控制流](../control-flow-and-functions/)
- 下一章：[数组、切片与视图](../arrays-and-slices/)
