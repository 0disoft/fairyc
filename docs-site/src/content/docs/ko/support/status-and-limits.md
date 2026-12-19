---
title: 현재 지원 범위와 제한 사항
description: Stage 0 프로토타입(v2.95.0)에서 현재 쓸 수 있는 기능과 아직 미지원인 영역을 정리합니다.
---

Fairy C는 실제 예제를 돌려 보며 개발 중인 **Stage 0 프로토타입**입니다. 시작하기 전에 현재 가능한 범위와 아직 부족한 부분을 확인해 두면 좋습니다.

> **검증 기준**: `2026-12-19` · `v2.95.0` · 커밋 [`abaea5ae`](https://github.com/0disoft/fairyc/commit/abaea5ae)

## 지금 쓸 수 있는 것

- **Linux GNU AMD64** 및 **Windows AMD64**용 비서명 사전 빌드 `fairyc`·`fairyc-lsp` 릴리스, 별도의 Apple Silicon(`macOS ARM64`) 개발 프리뷰
- 로컬 패키지, `[workspace]` 경로 의존성, 명시적 잠금(`fairy.toml`, `fairy.lock`, `fairyc lock`), Linux AMD64 GCC 및 Windows AMD64 MSVC(Visual Studio 2022 17.11 이상) 네이티브 잠금 준비(`fairyc prepare --all`)
- Windows AMD64 MSVC 검증 이미지 재사용, Linux AMD64 GCC 잠금 오브젝트 재사용, `fairyc check --locked --cache` 기반 MIR 재사용
- C11 백엔드 및 일부 Linux 타깃용 LLVM 네이티브 백엔드(고정 폭 벡터 지원은 `fairyc capabilities --matrix --json`으로 조회)
- `resource` 소유권 자동 정리(언어 22 `drop`, 언어 20/21 `cleanup`), 컴파일 타임 빌림 검사(언어 22 `view`/`edit`, 언어 20/21 `ref`/`ref mut`), 슬라이스 뷰, 의존 수명(`@depends_on`), `@effects(...)`
- 오버플로 트랩이 동작하는 정수 연산과 명시적 오류 처리(언어 22 `T fails E` / `try` / `catch`; 언어 20/21 `Option<T>` / `Result<T, E>` / `?`)
- 타깃 인식 C ABI 연동(`@repr(C)`, `extern C`, 동기식 C 콜백, `fairyc bind --review | --suggest-contracts | --compare-header`, `ffi-check`, `ffi-wrap`, `build-lib`, SQLite·zlib·libpng·Win32 예제)
- 내장 Stage 0 SDK(`fairyc-language/22` 기본 `2.2.0`; `fairyc-language/21` 기본 `2.0.0`)와 오프라인 레퍼런스 명령(`fairyc language --json`, `fairyc examples --list`)

Windows(MSVC + Windows SDK)와 Linux(GCC/Clang) 환경이 준비되어 있으면 위 기능들로 콘솔 도구, C 연동 라이브러리, 작은 Win32 프로그램을 직접 빌드해 볼 수 있습니다. 다만 `fairyc targets`를 실행하면 두 타깃(`x86_64-windows-msvc`, `x86_64-linux-gnu`) 모두 공식 사양 적합성 기준으로는 `supported: no`로 표시되는데, 이는 전체 표준 라이브러리와 전체 ABI 테스트가 아직 끝나지 않았기 때문입니다.

## 아직 지원하지 않거나 제한되는 부분

- **전 플랫폼·완제품 보장은 아직 아닙니다**: 모든 OS와 외부 C++ 라이브러리 호환, 일반적 성능 우위를 보장하는 단계는 아닙니다.
- **표준 라이브러리 범위**: 현재 SDK에 들어 있는 기본 모듈 외에 비동기 런타임, HTTP 클라이언트/서버, 크로스 플랫폼 GUI 프레임워크는 아직 없습니다.
- **원격 패키지 레지스트리 없음**: 공개 레지스트리는 없으며 로컬 경로 의존성과 오프라인 서명 패키지 번들(`fairyc package-bundle`)만 지원합니다.
- **고급 문법 제한**: 제네릭은 제한된 스칼라·템플릿 위주로 동작하며, 참조를 돌려주는 함수 포인터·클로저·일반 안전 콜백(`E2104`, `E5104`)과 안전 코드 내 `f32`/`f64` 일반 연산은 제한됩니다(주로 `@repr(C)` 레이아웃 및 일부 벡터·커널 기능에서 사용).
