---
title: 구조체, enum, switch
description: Fairy C(언어 23)의 struct, enum, switch 패턴 매칭, result[T, E], fails/try/catch 오류 처리를 익힙니다.
---

조금만 프로그램이 커져도 여러 값을 하나로 묶고, 성공/실패나 여러 상태 중 하나를 깔끔하게 표현하고 싶어집니다. Fairy C는 `struct`, `enum`, `switch`, 그리고 `result[T, E]`·`fails`·`try` 조합으로 이를 명확하게 다룹니다.

## 1. 구조체(`struct`)

관련된 필드를 묶어 새 타입을 만들 때는 `struct`를 씁니다. 다른 모듈에서도 필드나 타입에 접근할 수 있게 하려면 앞에 `export`를 붙입니다.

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

구조체 생성 시에는 선언 순서대로 필드 이름과 값을 `필드: 값` 형태로 적습니다.

## 2. 열거형(`enum`)과 C 호환 enum

여러 상태 중 하나를 표현하고 각 상태에 추가 데이터까지 담고 싶다면 `enum`을 씁니다.

```fairyc
enum ParseError {
    Empty
    InvalidByte {
        offset: u8
        byte: u8
    }
}
```

값을 만들 때는 기대하는 타입이 정해져 있다면 앞의 `ParseError.`를 생략하고 `.Empty`, `.InvalidByte { offset: 2, byte: 255 }`처럼 점(`.`)으로 시작해 간단히 생성합니다.

C 구조체 안에 들어가야 하는 단순 정수 열거형이라면 `@repr(c.uint)`처럼 C 정수 기반 표현을 지정할 수도 있습니다.

```fairyc
@repr(c.uint)
enum Status {
    Ready
    Busy
}
```

## 3. `switch` 패턴 매칭

`switch`는 모든 경우(variant)를 빠뜨리지 않고 처리했는지 컴파일러가 검사합니다. C처럼 `break`를 잊어서 다음 케이스로 넘어가는 실수(fallthrough)는 발생하지 않습니다.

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

- 각 `case`는 반드시 `{ ... }` 블록을 가집니다.
- 필요 없는 필드는 `_`로 무시할 수 있고, 마지막 줄에 식을 남기면 `switch` 전체가 값을 반환합니다.
- 모든 `case`를 빠짐없이 적어야 하므로, 나중에 `enum`에 새 상태를 추가했을 때 처리 누락을 컴파일러가 바로 알려 줍니다.

## 4. `result[T, E]`, `fails`, `try`, `catch`

이름 우선 문법(언어 22+)에서는 실패할 수 있는 함수 시그니처에 `-> T fails E`를 씁니다. 함수 본문 안의 `return 값`과 `fail 오류`는 각각 성공과 실패 `result[T, E]` 값을 만듭니다.

```fairyc
add_one(input: result[i32, ParseError]) -> i32 fails ParseError {
    n := try input
    return n + 1
}
```

- **`try 식`**: 실패(`err`)면 바깥 함수로 즉시 오류를 반환하고, 성공(`ok`)이면 안쪽 값을 꺼냅니다.
- **`catch err { ... }`**: 변수 초기화에서 오류를 직접 받아 처리할 수 있습니다(`v := fallible() catch err { return 1 }`). 연산은 한 번만 평가됩니다.
- **`option[T]`**: 값이 있을 수도 없을 수도 있을 때 `.some(값)` 또는 `.none`을 씁니다.

### 결과 무시 방지와 `discard`

`result`를 반환하는 함수를 부르고 결과를 아무 데도 쓰지 않으면 컴파일 에러(`E4101`)가 납니다. 정말로 결과를 버려도 괜찮은 상황이라면 `discard` 키워드로 명시합니다.

```fairyc
discard add_one(.err(.Empty))
```

일반 함수라도 반환값을 꼭 확인하게 만들고 싶다면 `@must_use` 속성을 붙일 수 있습니다.

---

다음 장에서는 고정 크기 배열과 안전하게 구간을 가리키는 슬라이스 뷰, 그리고 문자열 뷰의 차이를 알아봅니다.
- 이전: [함수와 제어문](../control-flow-and-functions/)
- 다음: [배열, 슬라이스, 문자열 뷰](../arrays-and-slices/)
