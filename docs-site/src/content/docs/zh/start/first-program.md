---
title: 第一个程序
description: 创建你的第一个 Fairy C（语言 23）包，阅读生成的代码，并运行检查、锁定、测试与原生构建。
---

让我们创建一个入门 Fairy C 包，逐行阅读生成的文件，并实际运行它。默认控制台模板使用 **`fairyc-language/23`（SDK `2.2.0`）**，沿用语言 22 语法并收紧了公开 C 所有权边界。

## 1. 创建新包

在编译器仓库外部选择一个空目录，并使用唯一的 `--uid` 运行 `fairyc new`：

```powershell
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
```

这会生成五个文件：`fairy.toml`、`src/main.fy`、`tests/main.fy`、`.gitignore` 和 `README.md`。

查看 `fairy.toml`：

```toml
schema = "fairyc.manifest/v1"

[package]
uid = "example.hello-fairy"
name = "hello-fairy"
version = "0.1.0"
language = "fairyc-language/23"
source = "src"
```

再查看 `src/main.fy`。语言 22 不需要文件顶部的 `module` 声明，也不使用行尾分号：

```fairyc
export answer() -> i32 {
    return 77
}

main() -> i32 {
    return answer() - 77
}
```

快速拆解一下这段代码：

- `export answer() -> i32` 将返回类型写在 `->` 之后，`export` 允许其他模块（例如 `tests/main.fy`）调用该函数。
- `main() -> i32` 是程序入口点。它返回的 `i32` 值就是进程的退出码（`77 - 77` 返回 `0`）。

> 旧版语言 21 项目（`--template v1`）仍使用 `module main;`、`pub fn i32 answer()` 和分号；`--template v2` 用于语言 22，`--template v4` 用于可选的语言 24 执行契约。新建控制台项目默认生成语言 23（`v3`）。

## 2. 检查语法、类型并显式生成锁文件

```powershell
fairyc check
```

预期输出：

```text
check ok: 1 instance(s), 1 source file(s), 2 MIR function(s), lock unlocked
```

`fairyc check` 不会创建或更新 `fairy.lock`。请先显式运行 `fairyc lock` 创建或刷新锁文件，之后再传入 `--locked` 验证清单与源码是否一致：

```powershell
fairyc lock
fairyc check --locked
```

## 3. 运行初始测试

`tests/main.fy` 已经包含了一个初始测试。之后若要添加更多测试，只需用 `@test` 标记函数即可：

```fairyc
use main as app

@test
answer_is_77() {
    assert(app.answer() == 77)
}
```

运行测试：

```powershell
fairyc test --locked
```

预期输出：

```text
test tests::main::answer_is_77 ... ok
test result: ok. 1 passed; 0 failed; lock verified
```

如果你希望将测试编译为原生二进制文件执行，而不是在解释器中运行，可以传入 `--native`（`fairyc test --native --locked`）。

## 4. 准备原生锁、运行与构建

在 Linux AMD64 GCC 和 Windows AMD64 MSVC（Visual Studio 2022 17.11 或更高版本）上，使用 `run --locked` 或 `build --locked` 之前请先准备原生构建锁：

```powershell
fairyc prepare --all
```

编译并运行一个临时原生二进制文件：

```powershell
fairyc run --locked
```

由于 `main()` 返回 `0`，进程会以退出状态 `0` 正常结束。如果想在 `build/hello-fairy.exe`（Windows）或 `build/hello-fairy`（Linux）保留编译后的可执行文件，可以运行：

```powershell
fairyc build --release --locked
```

## 新手常见踩坑

- <strong>在 `fairyc new` 中忘记 `--uid`</strong>：`--uid` 是必填参数，且至少需要两个由点号分隔的小写 kebab-case 分段（例如 `example.hello-fairy`）。
- <strong>`name` 或 `uid` 中包含大写字母</strong>：清单校验仅允许小写的 kebab-case 命名。
- <strong>生成锁文件前或修改 `fairy.toml` 后立即带 `--locked` 运行</strong>：`fairyc check` 不会更新 `fairy.lock`，请先显式运行 `fairyc lock`（执行锁定的原生 `build`/`run` 前需先运行 `fairyc prepare --all`）。
- <strong>执行 `build` 或 `run` 时出现退出码 `6`</strong>：未能找到宿主机 C 编译器（Windows 上为 MSVC + Windows SDK，Linux 上为 `gcc`/`clang`），或者链接失败。请运行 `fairyc doctor` 检查工具链识别情况。
