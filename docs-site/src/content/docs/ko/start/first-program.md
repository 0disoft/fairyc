---
title: 첫 프로그램
description: 새 Fairy C(언어 23) 프로젝트를 만들고, 생성된 코드를 읽어 보며 검사·잠금·테스트·실행까지 해 봅니다.
---

이제 직접 첫 번째 Fairy C 프로그램을 만들고 실행해 봅시다. 기본 콘솔 프로젝트는 **`fairyc-language/23` (SDK `2.2.0`)**으로 생성되며, 언어 22 문법을 그대로 쓰면서 공개 C 소유권 경계 검사가 강화됐습니다.

## 1. 새 프로젝트 만들기

컴파일러 저장소 바깥의 빈 폴더로 이동한 뒤 `fairyc new`로 시작 프로젝트를 만듭니다. 이때 패키지를 구분하는 고유 이름(`--uid`)을 꼭 함께 적어 주어야 합니다.

```powershell
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
```

명령이 성공하면 폴더 안에 다섯 파일이 생깁니다.

- `fairy.toml`: 프로젝트 설정 파일
- `src/main.fy`: 실제 프로그램 코드가 들어가는 곳
- `tests/main.fy`: 테스트 코드가 들어가는 곳
- `.gitignore`, `README.md`

먼저 `fairy.toml`을 열어 보면 이렇게 생겼습니다.

```toml
schema = "fairyc.manifest/v1"

[package]
uid = "example.hello-fairy"
name = "hello-fairy"
version = "0.1.0"
language = "fairyc-language/23"
source = "src"
```

그다음 `src/main.fy` 코드를 봅시다. 아주 간단합니다. 언어 22에서는 파일 상단의 `module` 선언이나 문장 끝 세미콜론(`;`)을 쓰지 않습니다.

```fairyc
export answer() -> i32 {
    return 77
}

main() -> i32 {
    return answer() - 77
}
```

한 줄씩 뜯어볼까요?

1. `export answer() -> i32`: 이름 뒤에 매개변수 `()`와 반환 타입 `-> i32`가 옵니다. `export`는 테스트 파일 같은 다른 모듈에서도 이 함수를 부를 수 있게 열어 준다는 뜻입니다.
2. `main() -> i32`: 프로그램이 시작하는 지점입니다. 여기서 `return`한 `i32` 숫자가 운영체제에 돌려주는 프로세스 종료 코드(exit code)가 됩니다. `77 - 77`은 `0`이므로 정상 종료를 뜻합니다.

> 기존 언어 21(`--template v1`) 프로젝트에서는 `module main;`, `pub fn i32 answer()`, 세미콜론(`;`) 문법을 씁니다. 언어 22는 `--template v2`, 선택형 언어 24 실행 계약은 `--template v4`로 선택할 수 있으며, 새 콘솔 프로젝트 기본값은 언어 23(`v3`)입니다.

## 2. 문법·타입 검사하고 잠금 파일 만들기 (`check`, `lock`)

실행 파일을 만들기 전에 먼저 코드에 문제가 없는지 검사해 봅시다.

```powershell
fairyc check
```

정상이라면 이런 문장이 나옵니다.

```text
check ok: 1 instance(s), 1 source file(s), 2 MIR function(s), lock unlocked
```

`fairyc check`는 `fairy.lock`을 만들거나 수정하지 않습니다. 먼저 `fairyc lock`으로 잠금 파일을 명시적으로 생성·갱신한 뒤 `--locked`를 붙여 검사합니다.

```powershell
fairyc lock
fairyc check --locked
```

## 3. 테스트 돌려보기 (`test`)

`tests/main.fy`에는 이미 `answer() == 77`을 확인하는 테스트가 하나 들어 있습니다. 새 테스트를 추가할 때는 함수 위에 `@test`를 붙이면 됩니다.

```fairyc
use main as app

@test
answer_is_77() {
    assert(app.answer() == 77)
}
```

테스트를 실행해 볼까요?

```powershell
fairyc test --locked
```

출력:

```text
test tests::main::answer_is_77 ... ok
test result: ok. 1 passed; 0 failed; lock verified
```

실제 네이티브 실행 파일로 컴파일해서 테스트하고 싶다면 `fairyc test --native --locked`를 쓰면 됩니다.

## 4. 직접 실행하고 빌드 파일 남기기 (`prepare`, `run`, `build`)

Linux AMD64 GCC와 Windows AMD64 MSVC(Visual Studio 2022 17.11 이상)에서 `--locked`로 `run`이나 `build`를 실행하려면 먼저 네이티브 잠금을 준비합니다.

```powershell
fairyc prepare --all
```

임시 실행 파일을 만들어 곧바로 실행하고 치워 주려면 `run`을 씁니다.

```powershell
fairyc run --locked
```

`main()`이 `0`을 반환했으니 아무 오류 없이 종료 코드 `0`으로 끝납니다. 만약 `build/hello-fairy.exe`(Linux는 `build/hello-fairy`)처럼 실행 파일을 폴더에 남겨 두고 싶다면 `build` 명령을 씁니다.

```powershell
fairyc build --release --locked
```

## 처음 해 볼 때 자주 걸리는 부분

- **`--uid`를 빼먹은 경우**: `fairyc new`는 `--uid example.hello-fairy`처럼 점(`.`)으로 나뉜 두 단어 이상의 소문자 ID가 꼭 필요합니다.
- **이름에 대문자를 쓴 경우**: 패키지 `name`과 `uid`는 모두 소문자와 하이픈(`-`)만 허용합니다.
- **잠금 전에 `--locked`를 쓰거나 `fairy.toml`을 고친 직후인 경우**: `fairyc check`는 `fairy.lock`을 갱신하지 않으므로 먼저 `fairyc lock`을 실행해 주세요(잠금 네이티브 `build`/`run` 전에는 `fairyc prepare --all` 실행).
- **`run`/`build`에서 종료 코드 `6`이 난 경우**: C 컴파일러(Windows는 MSVC/SDK, Linux는 `gcc`/`clang`)를 찾지 못했다는 뜻이니 `fairyc doctor`로 툴체인 탐색 상태를 확인해 주세요.
