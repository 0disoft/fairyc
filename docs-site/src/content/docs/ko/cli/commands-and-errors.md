---
title: CLI 사용법과 자주 만나는 오류
description: fairyc v4.38.0 주요 명령어 정리와 함께 자주 만나는 컴파일·실행 오류 해결법을 알려드립니다.
---

개발할 때 자주 쓰게 되는 `fairyc` 명령어와, 에러 코드가 떴을 때 해결하는 방법을 정리했습니다.

## 자주 쓰는 명령어

| 명령어 | 언제 쓰나요? |
| --- | --- |
| `fairyc new <이름> --uid <고유ID> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | 콘솔(기본 `v3` / 언어 23, 선택형 `v4`는 언어 24, `v2`는 언어 22, `v1`은 언어 21) 또는 Win32 데스크톱 프로젝트 생성 |
| `fairyc check [--locked] [--cache]` | 실행 파일은 안 만들고 문법·타입·빌림·효과 검사 (`fairy.lock` 수정 안 함) |
| `fairyc effects --json [--trace]` | 언어 24 실행 계약 비용(`alloc`, `wait`, `device`, `submit`)과 `E7103` 추적 조회 |
| `fairyc lock [--native]` | 소스와 선택적 네이티브 입력을 `fairy.lock`에 명시적으로 기록 |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | Linux AMD64 GCC 및 Windows AMD64 MSVC 네이티브·Linux 호스트 라이브러리 잠금 준비 |
| `fairyc build [--release] [--locked] [--cache] [--explain-cache[=v2]]` | `build/` 아래에 네이티브 실행 파일 생성 (`--release`는 최적화) |
| `fairyc run [--release] [--locked] [-- <인자...>]` | 임시로 빌드해서 바로 실행 (`--` 뒤 인자와 stdin 전달) |
| `fairyc test [--native] [--release] [--locked]` | `tests/` 아래 테스트를 인터프리터 또는 네이티브 바이너리(`--native`)로 실행 |
| `fairyc fmt --check [--workspace \| <파일.fy>]` / `fairyc fix --preview` | 포맷 검사 또는 자동 수정 미리보기 |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | C 헤더 점검, 타깃별 ABI 바인딩 검증, 핸들 소유권 계약 제안 |
| `fairyc ffi-check <모듈> --header <헤더>` / `fairyc ffi-wrap <모듈> [--results]` | C 어댑터 선언·소유권 리포트 검사 또는 C11 헬퍼 생성 |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | C에서 호출 가능한 정적 라이브러리와 헤더 빌드(Linux GNU AMD64 호스트 라이브러리는 `--host-library --locked [--release] --output <build/library.so>`) |
| `fairyc package [--locked] [--json]` | Windows x64 Win32 프로젝트 릴리스 빌드 및 무서명 로컬 ZIP 검증·생성 |
| `fairyc ownership-diff --contracts <dir> [cand]` / `--callers` / `<이전> <이후>` | 언어 23 `v7` 계약, 호출자 호환성 또는 워크스페이스 소유권 차이 비교 |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | 검토 기반 언어 24 전환 미리보기·적용(`--from 2 --to 3` 및 `--plan` 포함) |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `package-bundle --v2 [--mixed-modules]` | 디스패치·재사용 리포트 조회 또는 검증된 패키지·혼합 모듈 번들 교환 |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | 실험적 브라우저 Wasm 라이브러리(`--plan --frame-contract --frame-buffer-v2` 포함), TypeScript 바인딩 및 링크 캐시 빌드 |
| `fairyc language --json` / `fairyc examples --list \| --topic <이름>` | 내장 언어 23 문법 메타데이터와 예제 오프라인 조회 |
| `fairyc doctor [--workspace --json]` / `fairyc targets` | 호스트 C 툴체인·캐시·오프라인 준비 상태와 타깃 지원 현황 확인 |
| `fairyc explain <에러코드>` / `fairyc explain ownership <파일>:<줄>` | 진단 코드 설명 또는 소유권 경로 추적 |

`fairyc experimental ...` 명령들은 컴파일러 개발자용 실험 명령이므로 일반 프로젝트에서는 위 기본 명령들을 사용하세요.

## 종료 코드 빠르게 읽기

명령이 실패했을 때 프로세스 종료 코드만 봐도 어디서 막혔는지 바로 알 수 있습니다.

- **`0`**: 성공 (`run`에서는 내 프로그램의 종료 코드도 그대로 전달)
- **`2`**: 명령어 옵션이나 인자를 잘못 적음
- **`3`**: 내 코드에 문법·타입·빌림·`@effects` 오류 있음
- **`5`**: 실행 도중 정수 오버플로, 0으로 나누기, `assert` 실패로 멈춤(trap)
- **`6`**: C 컴파일러(MSVC / GCC / Clang)를 못 찾았거나 링크 실패
- **`7`**: `fairy.toml`이나 `fairy.lock`이 맞지 않음 (`fairyc lock` 또는 `fairyc prepare --all` 실행 필요)

## 자주 만나는 오류와 해결법

에러 메시지에 코드(예: `E2101`)가 나오면 터미널에 `fairyc explain E2101`을 쳐서 자세한 설명을 볼 수 있습니다. 자주 부딪히는 항목은 다음과 같습니다.

1. **`E1001` — 변수 초기화 빠짐**: 값 없이 선언할 수 없습니다. `var count: i32 = 0`처럼 초기값을 꼭 넣어 주세요.
2. **`E1006` / `E0009` — 타입 섞임 또는 연속 비교**: `usize`와 `i32`를 그냥 더할 수 없고, `0 < x < 10` 대신 `(0 < x) && (x < 10)`으로 괄호를 넣어 주세요.
3. **`E1101` — 이미 넘긴 `resource` 또 사용**: 함수에 `move`로 넘겨준 자원을 뒤에서 다시 쓰면 납니다. 호출 뒤에도 써야 한다면 매개변수를 `view`나 `edit`로 바꿔 보세요.
4. **`E2101` — 빌린 동안 원본 수정**: `r := view data`로 빌려놓고 아래에서 계속 쓰는데 중간에 `data`를 고치려고 하면 납니다. 읽기 빌림(`view`) 사용이 끝난 뒤 수정하세요.
5. **`E4101` — `result` 결과 안 챙김**: 파일 열기나 `io.write`의 `result`를 그냥 무시하면 에러가 납니다. `switch`, `try`, `catch`, 또는 `discard`로 처리하세요.
6. **`E7102` — `@effects(...)` 누락**: 콘솔이나 파일을 건드리는 함수를 불렀는데 내 함수 선언 위에 `@effects(console)` 등을 안 적었을 때 발생합니다.
7. **`E7103` — 언어 24 실행 계약 위반**: `[execution]` 엔트리가 허용되지 않은 비용(`alloc`, `wait`, `device`, `submit`)이나 알 수 없는 연산에 도달했을 때 발생합니다. `fairyc effects --json --trace`로 호출·정리 경로를 확인하세요.
