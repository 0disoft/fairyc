---
title: 함수와 제어문
description: Fairy C(언어 23)의 함수 선언, 제네릭 함수, if 표현식, 범위·컬렉션·조건 for 루프, defer 문법을 배웁니다.
---

변수를 배웠으니 이제 흐름을 제어하는 함수, 조건문, 반복문을 살펴볼 차례입니다. 언어 23(언어 22와 공통인 이름 우선 문법)은 `이름(매개변수) -> 반환타입` 형식과 통합 `for` 루프를 사용합니다.

## 1. 함수 선언

함수는 `이름(매개변수) -> 반환타입` 형태로 씁니다. 반환 타입을 생략하면 반환값이 없는 함수(기존 `void`)가 됩니다.

```fairyc
clamp(value: i32, minimum: i32, maximum: i32) -> i32 {
    if value < minimum { return minimum }
    if value > maximum { return maximum }
    return value
}

log_step() {
    // 반환 타입을 생략하면 return 없이 끝나도 됩니다.
}
```

C나 Rust와 달리 **함수 본문 마지막 줄을 자동 반환하지 않습니다**. 값을 돌려주려면 꼭 `return 값`을 써야 합니다.

### `@inline` 함수 힌트

제네릭이 아닌 작은 도우미 함수에는 `@inline`을 붙여 인라인 확장을 요청할 수 있습니다.

```fairyc
@inline
export combine(a: i32, b: i32) -> i32 {
    return a + b
}
```

## 2. 제네릭 함수 (`[T]`)

함수 이름 뒤에 `[T]`를 붙이고 호출할 때 `@[i32]`처럼 구체적인 타입 인자를 넘깁니다.

```fairyc
pick_first[T](first: T, second: T) -> T {
    return first
}

demo_generic() -> i32 {
    return pick_first@[i32](77, 0)
}
```

- 컴파일 타임에 타입 인자별로 특수화(specialization)됩니다.
- 언어 23/22에서는 `struct Box[T]`, `resource Box[T]`, 상수 차원 매개변수(`[const N: usize]`)도 지원합니다.
- 참고: 기존 언어 20/21의 제한된 `fn i32(i32)` 값 캡처 클로저는 이름 우선 문법 범위에서 아직 전부 지원되지 않습니다.

## 3. 표현식으로 쓰는 `if / else`

이름 우선 문법(언어 22+)에서는 `if` 조건에 괄호를 생략할 수 있습니다. 각 블록의 마지막 식이 값을 만들어 내면 `if` 자체가 하나의 표현식이 됩니다.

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

모든 갈래의 타입은 서로 같아야 합니다.

## 4. 통합 `for` 루프

언어 23/22에서는 조건 루프, 범위 루프, 컬렉션 순회를 모두 `for` 하나로 씁니다.

```fairyc
// 조건 루프 (while 대신)
var n: i32 = 0
for n < 5 {
    n += 1
}

// 반열린 범위 루프 (0 <= i < 10, i는 usize)
var sum: usize = 0
for i in 0..10 {
    if i == 3 { continue }
    if i == 8 { break }
    sum += i
}

// 배열·뷰 순회 (요소 복사 읽기)
items: [4]i32 = [10, 20, 30, 40]
var total: i32 = 0
for item in items {
    total += item
}
```

- `for i in start..end`는 양쪽 `usize` 경계를 왼쪽에서 오른쪽 순서로 한 번만 평가합니다.
- 무한 루프는 조건 없이 `for { ... }`로 씁니다.
- `for item in items`는 현재 이름 있는 배열 또는 `view`에서 요소를 복사해 순회합니다.

## 5. `assert`, `defer`, `source_location()`

- **`assert(조건)`**: 조건이 거짓이면 실행을 즉시 중단합니다. 테스트나 빠른 검증에 자주 씁니다.
- **`defer 함수호출()`**: 현재 블록이 끝나기 직전(정상 종료든 `return`이든)에 해당 반환값 없는 함수 호출이 실행됩니다. 등록 시점에 스칼라 인자 값을 미리 평가해 두며, 블록의 자원 `drop`보다 먼저 실행됩니다.
- **`source_location()`**: `"src/main.fy:12:5@240"` 같은 현재 코드 위치를 `view str` 문자열로 돌려주는 내장 함수입니다.

---

다음 장에서는 데이터를 묶는 `struct`, 상태를 구분하는 `enum`, 그리고 패턴 매칭 `switch`와 `result[T, E]` / `fails` / `try` 오류 처리를 배웁니다.
- 이전: [변수, 타입, 연산자](../basics/)
- 다음: [구조체, enum, switch](../structs-enums-and-errors/)
