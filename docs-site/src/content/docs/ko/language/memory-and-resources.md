---
title: 소유권, 빌림, resource와 region
description: Fairy C(언어 23)의 move와 Copy, view/edit 빌림, resource drop, region, @effects, unsafe/원시 포인터를 이해합니다.
---

Fairy C를 처음 볼 때 가장 낯설지만 핵심이 되는 부분입니다. C처럼 메모리를 직접 다루면서도 "해제된 포인터 다시 쓰기"나 "정리 코드 깜빡하기"를 컴파일러가 막아 주는 장치들이 여기에 모여 있습니다.

## 1. 복사(Copy)와 소유권 이동(`move`)

정수(`i32`), `bool`, 작은 일반 `struct` 같은 값들은 다른 변수나 함수로 넘길 때 값이 그대로 복사(Copy)됩니다. 원래 변수를 계속 써도 문제없습니다.

반대로 파일 핸들이나 동적 버퍼처럼 `resource`로 정의된 값은 단 하나의 변수만 주인(소유자)이 될 수 있습니다. 이름 우선 문법(언어 22+)에서는 이름 있는 자원을 소비하는 위치에서 `move 이름`을 명시하며, 넘긴 뒤 원래 변수를 다시 쓰려고 하면 컴파일러가 `E1101` 에러로 막습니다.

## 2. 빌리기: `view`와 `edit`

주인이 가진 값을 넘겨주지 않고 잠시만 보거나 고치고 싶다면 **빌림(borrow)**을 씁니다.

- **`view T` (읽기 전용 빌림)**: 여러 군데에 동시에 빌려 줄 수 있습니다.
- **`edit T` (배타적 가변 빌림)**: 한 번에 딱 한 곳에만 빌려 줄 수 있습니다.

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

참조를 통해 실제 값을 읽거나 고칠 때는 포인터처럼 `*n`을 씁니다. 함수가 빌려 받은 참조를 반환할 때는 `from 매개변수명`으로 반환 참조의 출처를 적어야 하며, 함수 내부 지역 변수의 참조를 바깥으로 반환할 수는 없습니다.

## 3. 자동 정리 블록: `resource`와 `drop`

C에서는 `malloc`/`free`, `CreateFile`/`CloseHandle`을 짝지어야 해서 중간에 `if (...) { return ... }`로 빠져나가면 정리를 놓치기 쉽습니다. 이름 우선 문법(언어 22+)에서는 `resource` 안에 `drop { ... }` 블록을 한 번만 적어 두면 됩니다.

```fairyc
resource Buffer {
    data: *u8

    drop {
        // 변수가 스코프를 벗어나거나 early return할 때 자동 실행 (수신자는 self)
    }
}
```

- 소유자가 다른 곳으로 이동하지 않고 스코프 끝에 도달하면 컴파일러가 `drop`을 자동으로 끼워 넣어 줍니다.
- `resource`의 내부 필드는 해당 모듈 밖에서는 비공개(private)로 보호됩니다.
- 정리 코드 자체가 파일 닫기나 잠금 해제 같은 효과를 일으킨다면 자원 선언에 `@effects(...)`를 붙여야 하며, 이 자원을 사용하는 호출자도 해당 효과를 함께 선언해야 합니다(`E7102`).
- 다른 자원에 의존하는 자식 자원은 `@depends_on(a, b)`로 소유자보다 먼저 정리되도록 선언할 수 있습니다.

## 4. `region`: 한꺼번에 빌리고 한꺼번에 비우기

잠깐 쓰고 버릴 임시 버퍼들을 매번 개별 해제하기 번거로울 때는 `region` 구문을 씁니다.

```fairyc
use std.alloc

use_scratch(arena: alloc.Arena) -> i32 {
    var mutable_arena := move arena
    region scratch in edit mutable_arena {
        // 이 블록 안에서 scratch에 할당한 임시 데이터는
        // 블록을 빠져나갈 때 한꺼번에 정리됩니다.
    }
    return 0
}
```

## 5. `@effects(...)`: 함수가 바깥세상에 닿는지 표시하기

파일, 콘솔, 네트워크 같은 외부 권한을 건드리는 함수에는 `@effects(...)`를 적습니다.

```fairyc
@effects(console)
greet() {
    // 콘솔 출력 호출 가능
}
```

자주 쓰이는 효과 이름은 `console`, `filesystem`, `environment`, `process`, `network`, `clock`, `random` 등입니다. `@effects(console)`이 붙은 함수를 부르는 상위 함수 역시 `@effects(console)`을 선언해야 합니다(`E7102`). 아무것도 붙이지 않으면 외부 효과 없는 순수한 함수로 취급됩니다. 선택형 언어 24(`--template v4`)에서는 비용 상한 4종(`alloc`, `wait`, `device`, `submit`)과 `[execution]` 엔트리 프로파일(`frame.update`, `frame.submit`, `kernel.irq`)이 추가되며 `fairyc effects --json --trace`로 검사합니다(`E7103`).

## 6. `unsafe`와 원시 포인터(`*T` / `*const T`)

Win32 API나 C 라이브러리를 부를 때는 컴파일러가 메모리 수명을 자동으로 증명할 수 없으므로 `unsafe { ... }` 블록과 원시 포인터(`*T`, `*const T`)를 씁니다.

```fairyc
extern C c_free(p: consume *void)
```

- 언어 22+의 `extern C` 선언은 각 원시 포인터 매개변수에 `borrow`, `consume`, `retain`, `out owned` 같은 소유권 계약(또는 `@ffi_unchecked`)을 명시합니다. 언어 23에서는 공개 C 소유권 경계를 강화하는 `@ffi_release`가 추가됐습니다.
- 원시 포인터 역참조, 포인터 캐스트, `extern C` 함수 호출은 반드시 `unsafe` 함수 또는 `unsafe { ... }` 안에서만 허용됩니다.
- `unsafe`는 `@effects(...)` 검사를 면제해 주지 않습니다.
- `null` 리터럴은 원시 포인터(`*T`, `*const T`) 초기화와 `p == null` / `p != null` 비교에만 사용할 수 있으며, 안전한 `view T` / `edit T`에는 넣을 수 없습니다.

---

다음 장에서는 파일 경로로 모듈이 결정되는 `use` 임포트, `fairy.toml` 프로젝트 설정, 그리고 `std.*` 표준 라이브러리를 살펴봅니다.
- 이전: [배열, 슬라이스, 문자열 뷰](../arrays-and-slices/)
- 다음: [모듈, 패키지, 표준 라이브러리](../modules-and-projects/)
