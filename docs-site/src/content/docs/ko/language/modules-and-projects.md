---
title: 모듈, 패키지, 표준 라이브러리
description: Fairy C(언어 23)의 경로 기반 모듈, use 임포트, export 가시성, fairy.toml 워크스페이스와 std 표준 모듈을 알아봅니다.
---

단일 파일 연습을 넘어가면 기능을 여러 파일과 패키지로 나누고, 표준 라이브러리를 가져다 쓰게 됩니다. Fairy C는 헤더 파일(`#include`)이나 매크로 전처리기 없이 파일 경로 기반 모듈 시스템을 씁니다.

## 1. 파일 경로가 곧 모듈 이름

이름 우선 문법(언어 22+)에서는 파일 상단에 `module ...;` 선언을 쓰지 않습니다. `fairy.toml`의 `source = "src"` 기준 파일 경로가 곧 모듈 이름입니다(`src/app/math.fy` → `app.math`).

```fairyc
export add(a: i32, b: i32) -> i32 {
    return a + b
}
```

- **`export`**: 다른 모듈에서 가져다 쓸 수 있게 열어 주는 키워드입니다. 안 붙이면 같은 파일/모듈 내부 전용입니다.
- **전처리기 없음**: `#include`, `#define`, 매크로 치환 같은 전처리 단계가 없습니다.

## 2. `use` 임포트

`use` 문은 파일 맨 위에 선언합니다. `as 별칭`을 생략하면 경로의 마지막 조각이 기본 별칭이 됩니다(`use std.io` → `io`). `mem`, `mmio`, `cpu`, `simd`, `atomic`은 예약 별칭입니다.

```fairyc
use app.math as math
use std.io

@effects(console)
main() -> i32 {
    v := math.add(70, 7)
    _ := io.write_i32(v) catch err {
        return 1
    }
    return 0
}
```

와일드카드 임포트나 순환 임포트는 허용되지 않습니다.

## 3. `fairy.toml`과 `fairy.lock`

패키지 설정은 `fairy.toml`에 적습니다. 직접 의존하는 로컬 경로는 `[dependencies]` 아래에 연결합니다.

```toml
schema = "fairyc.manifest/v1"

[package]
uid = "example.my-app"
name = "my-app"
version = "0.1.0"
language = "fairyc-language/23"
source = "src"

[workspace]
members = ["libs/answer"]

[dependencies.answer]
path = "libs/answer"
version = "0.1.0"
features = []
```

- `[workspace]`를 루트 `fairy.toml`에 두면 여러 앱/라이브러리 패키지를 한 묶음으로 관리할 수 있습니다.
- `fairyc check`는 `fairy.lock`을 수정하지 않습니다. **`fairyc lock`**으로 잠금 파일을 명시적으로 생성·갱신하고, `--locked`를 붙여 잠금 일치를 검증합니다.
- Linux AMD64 GCC와 Windows AMD64 MSVC에서 잠금 네이티브 `build`/`run` 전에는 `fairyc prepare --all`을 실행합니다.
- Windows GUI 앱처럼 링킹 설정이 필요할 때는 `fairy.windows.json` 매니페스트를 함께 둡니다.

## 4. 기본 내장 `std.*` 모듈 (SDK `2.2.0`)

언어 23(`SDK 2.2.0`)은 아래 이름 우선 모듈들을 내장하고 있습니다.

| 모듈 | 주요 역할 | 대표 기능 |
| --- | --- | --- |
| `std.io` | 콘솔 입출력 (`@effects(console)`) | `write`, `write_i32`, `write_i64`, `write_u32`, `write_bytes`, `write_stderr` |
| `std.text` | UTF-8 문자열 & `CString` 도구 | `validate_utf8`, `copy`, `append`, `as_bytes`, `from_buffer`, `into_buffer` |
| `std.bytes` | 바이트 버퍼(`Buffer`)와 슬라이스 도구 | `empty`, `with_capacity`, `copy`, `len`, `equal`, `compare`, `decode_lower_hex` |
| `std.fs` | 파일 열기·읽기·쓰기 (`@effects(filesystem)`) | `open_read_utf8`, `create_truncate_utf8`, `File`, `FileError` |
| `std.num` | 안전한 문자열 파싱과 좁히기 변환 | `parse_i64_decimal`, `format_i64_decimal`, `u8_from_i64`, `usize_from_i64`, `i64_from_usize` |
| `std.process` | 실행 인자 접근 | `arg_count`, `arg` |
| `std.alloc` | 명시적 아레나 할당 인터페이스 | `Arena`, `create`, `error_status` |

SDK `2.2.0`에서 임포트 시 선택되는 옵션 모듈은 `std.vec`, `std.json`, `std.allocator`, `std.memory`, `std.search`, `std.numeric`, `std.simd`, `std.matcher`, `std.scratch`, `std.engine`입니다.

이제 기본 문법부터 모듈 구성까지 모두 훑었으니, 실제 C 연동과 Win32 예제로 넘어가 보겠습니다.

- 이전: [소유권, 빌림, resource와 region](../memory-and-resources/)
- 다음: [C 연동과 Win32 앱](../../examples/c-interop-and-win32/)
