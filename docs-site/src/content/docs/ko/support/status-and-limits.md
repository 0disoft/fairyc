---
title: 현재 지원 범위와 제한 사항
description: Stage 0 프로토타입(v4.38.0 릴리스)에서 현재 쓸 수 있는 기능과 아직 미지원인 영역을 정리합니다.
---

Fairy C는 `Apache-2.0 WITH LLVM-exception` 라이선스로 개발 중인 **Stage 0 프로토타입**입니다. 시작하기 전에 현재 가능한 범위와 아직 부족한 부분을 확인해 두면 좋습니다.

> **검증 기준**: `2026-12-23` · `v4.38.0` 공개 릴리스 · 커밋 [`972726047`](https://github.com/0disoft/fairyc/commit/9727260478b8cf284b676163b4e285edc2f6a7b2)

**[v4.38.0 · 릴리스 노트](https://github.com/0disoft/fairyc/blob/main/docs/ops/v4.38.0-notes.md)** — `riscv64-none-elf` · `x86_64-none-elf`. 실험용 ELF 오브젝트만 생성합니다. 보드에 맞는 시작 코드와 링커 스크립트가 필요합니다. **v4.38.0 정식 배포 범위는 컴파일러와 LSP입니다.** 독립 운영자 검증은 완료되지 않았으며 Brownie 운영 전환 검토는 보류 중입니다.

> **주의**: `v7.7.0` 버전이 나오기 전까지는 중요한 프로젝트에 사용하는 것을 권장하지 않습니다. `v7.0.0`이 릴리스되면 이전의 모든 릴리스와 하위 의존성은 제거됩니다.

## 지금 쓸 수 있는 것

- **Linux GNU AMD64** 및 **Windows AMD64**용 비서명 사전 빌드 `fairyc`·`fairyc-lsp` 릴리스(`v4.38.0`), 별도의 Apple Silicon(`macOS ARM64`) 개발 프리뷰
- 로컬 패키지, `[workspace]` 경로 의존성, 명시적 잠금(`fairy.toml`, `fairy.lock`, `fairyc lock`), Linux AMD64 GCC 및 Windows AMD64 MSVC(Visual Studio 2022 17.11 이상) 네이티브 잠금 준비(`fairyc prepare --all`, Linux GNU AMD64 호스트 라이브러리 `prepare --host-library` / `build-lib --host-library --locked` 포함)
- Windows AMD64 MSVC 검증 이미지 재사용, Linux AMD64 GCC 잠금 오브젝트 재사용, MIR 재사용(`fairyc check --locked --cache`), 선택적 혼합 모듈 번들(`--v2 --mixed-modules`), Wasm 링크 캐시
- C11 백엔드, 일부 Linux 타깃용 LLVM 네이티브 백엔드(`fairyc capabilities --matrix --json`), 검사된 JS/TypeScript 바인딩·`Frames v2`(`--frame-buffer-v2`)·언어 24 브라우저 동등성을 포함한 실험적 `wasm32-unknown-emscripten` 브라우저 라이브러리 타깃(`v3.5`~`v4.38`)
- 공개 C 소유권 경계를 강화한 기본 콘솔 `fairyc-language/23`(`@ffi_release`, `v7` 인터페이스 증거, `ownership-diff --contracts` / `--callers`, `migrate --from 2 --to 3 --check --json`)
- 선택형 `fairyc-language/24` 실행 계약(`--template v4`, `[execution]`, `alloc`/`wait`/`device`/`submit`, `fairyc effects --json --trace`, `E7103`, 검토 기반 `migrate --from 3 --to 4 --plan-effects --json` / `--accept-effects <sha256>`), `std.scratch`와 `std.engine`
- `resource` 소유권 자동 정리(언어 22~24 `drop`, 언어 20/21 `cleanup`), 컴파일 타임 빌림 검사(언어 22~24 `view`/`edit`, 언어 20/21 `ref`/`ref mut`), 슬라이스 뷰, 의존 수명(`@depends_on`), `@effects(...)`
- 오버플로 트랩이 동작하는 정수 연산, 단정밀도(`f32`) 산술 및 검사된 변환(`v3.12`~`v3.14`), 명시적 오류 처리(언어 22~24 `T fails E` / `try` / `catch`; 언어 20/21 `Option<T>` / `Result<T, E>` / `?`)
- 타깃 인식 C ABI 연동(`@repr(C)`, `extern C`, 동기식 C 콜백, `fairyc bind`, `ffi-check`, `ffi-wrap --results`, `build-lib`, SQLite·zlib·libpng·Win32·Brownie Wasm 예제)
- 내장 Stage 0 SDK(`fairyc-language/22`~`24` 기본 `2.2.0`; `fairyc-language/21` 기본 `2.0.0`)와 오프라인 레퍼런스 명령(`fairyc language --json`, `fairyc examples --list`)

Windows(MSVC + Windows SDK)와 Linux(GCC/Clang) 환경이 준비되어 있으면 위 기능들로 콘솔 도구, C 연동 라이브러리, 작은 Win32 프로그램을 직접 빌드해 볼 수 있습니다. 다만 `fairyc targets`를 실행하면 두 타깃(`x86_64-windows-msvc`, `x86_64-linux-gnu`) 모두 공식 사양 적합성 기준으로는 `supported: no`로 표시되는데, 이는 전체 표준 라이브러리와 전체 ABI 테스트가 아직 끝나지 않았기 때문입니다.

## 아직 지원하지 않거나 제한되는 부분

- **전 플랫폼·완제품 보장은 아직 아닙니다**: 모든 OS와 외부 C++ 라이브러리 호환, 일반적 성능 우위를 보장하는 단계는 아닙니다.
- **표준 라이브러리 범위**: 현재 SDK에 들어 있는 기본 모듈 외에 비동기 런타임, HTTP 클라이언트/서버, 크로스 플랫폼 GUI 프레임워크는 아직 없습니다.
- **원격 패키지 레지스트리 없음**: 공개 레지스트리는 없으며 로컬 경로 의존성과 오프라인 서명 패키지 번들(`fairyc package-bundle`)만 지원합니다.
- **고급 문법·타깃 제한**: 제네릭은 제한된 스칼라·템플릿 위주로 동작하며, 참조를 돌려주는 함수 포인터·클로저·일반 안전 콜백(`E2104`, `E5104`)은 제한되고, `wasm32-unknown-emscripten`은 실험적 라이브러리 전용 타깃입니다.
