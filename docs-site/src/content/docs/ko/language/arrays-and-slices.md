---
title: 배열, 슬라이스, 문자열 뷰
description: Fairy C(언어 23)의 고정 배열 [N]T, 슬라이스 뷰 view []T / edit []T, 범위 슬라이싱, str/[]u8/CStr 차이를 배웁니다.
---

시스템 프로그래밍에서는 데이터를 연속된 메모리 블록으로 다루는 일이 많습니다. Fairy C는 길이가 컴파일 시점에 정해지는 **고정 배열**과, 메모리를 복사하지 않고 일부 구간만 안전하게 빌려 보는 **슬라이스 뷰**를 제공합니다.

## 1. 고정 크기 배열 (`[N]T`)

이름 우선 문법(언어 22+)에서는 배열 타입을 `[개수]요소타입` 형태로 씁니다. (현재 Stage 0에서 고정 배열 길이는 `1`~`4096` 범위를 지원합니다.)

```fairyc
scores: [3]i32 = [10, 20, 30]
var buffer: [16]u8 = [0 repeat 16]   // 0으로 16칸 채우기

len: usize = scores.len              // 3 (usize)
first: i32 = scores[0]
buffer[1] = 65                       // var 배열이므로 수정 가능
buffer[1] += 1                       // 66
```

- **인덱스는 `usize`입니다**: `scores[i]`의 인덱스 타입은 `usize`입니다. 리터럴 `0`, `1`은 문맥상 자동으로 `usize`로 처리됩니다.
- **경계 밖 접근은 실행 중단(trap)**: `scores[5]`처럼 배열 길이 이상을 읽거나 쓰려고 하면 즉시 `bounds` 트랩으로 멈춥니다.

구조체 안에 고정 길이 배열을 필드로 넣는 것도 지원됩니다(`@repr(C)` 제외).

```fairyc
struct Packet {
    bytes: [8]u8
    length: usize
}
```

## 2. 슬라이스 뷰(`view []T`, `edit []T`)

함수에 배열을 넘길 때마다 통째로 복사하면 무겁습니다. 이럴 때는 시작 위치와 길이만 빌려 오는 **슬라이스 뷰**를 씁니다.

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

- **`view []T`**: 읽기 전용 뷰입니다. `.len`, `.is_empty`, `data[index]` 읽기가 됩니다.
- **`edit []T`**: 값을 수정할 수 있는 가변 뷰입니다. 원본 배열이 `var`여야 합니다.

### 구간 잘라 보기(`arr[start..end]`)

`view []u8` 뷰나 이름 붙은 고정 배열에서 일부분만 잘라 볼 수 있습니다. 끝 인덱스(`end`)는 포함되지 않는 반열린 구간(`start <= index < end`)입니다.

```fairyc
full: view []u8 = b"Fairy C"
head: view []u8 = full[0..5]   // b"Fairy"
tail: view []u8 = full[6..]    // b"C"
all: view []u8 = full[..]      // 전체 범위
```

범위가 역전되거나 길이를 넘으면 역시 `bounds` 트랩이 발생합니다.

## 3. 문자열과 바이트 리터럴 한눈에 구분하기

| 리터럴 | 타입 | 특징과 용도 |
| --- | --- | --- |
| `"Fairy"` | `view str` | UTF-8 검증된 문자열 뷰. `.len`과 `.is_empty` 지원 (바이트 길이) |
| `b"Fairy\xff"` | `view []u8` | 임의의 바이트열 뷰. 인덱싱(`b[0]`), 슬라이싱(`b[1..3]`) 가능 |
| `c"Fairy"` | `view CStr` | 끝에 `\0`(NUL) 바이트가 보장되어 C API에 바로 넘기기 좋음 |

`view str`은 UTF-8 정합성을 지키기 위해 `s[0]` 같은 임의 바이트 인덱싱을 허용하지 않습니다. 바이트 단위로 다뤄야 한다면 `text.as_bytes(s)`(`use std.text`)로 `view []u8` 뷰를 얻은 뒤 사용하세요.

---

다음 장에서는 소유권 이동(`move`), `view`/`edit` 빌림 규칙, 자동 소멸 `resource`와 `drop`, `region`, `@effects`, `unsafe`/원시 포인터를 정리합니다.
- 이전: [구조체, enum, switch](../structs-enums-and-errors/)
- 다음: [소유권, 빌림, resource와 region](../memory-and-resources/)
