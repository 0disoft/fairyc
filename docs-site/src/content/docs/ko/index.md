---
title: Fairy C
description: 명시적인 자원 관리, 빌림 검사, C 연동을 갖춘 실험적 네이티브 시스템 프로그래밍 언어입니다.
---

Fairy C는 C 언어처럼 가볍고 빠른 네이티브 프로그램을 만들면서도, 메모리 해제 누락이나 잘못된 참조 사용 같은 실수를 컴파일러가 미리 잡아 주는 시스템 프로그래밍 언어입니다.

현재 `fairyc` 컴파일러(`v4.43.0`)는 Go로 만든 Stage 0 프로토타입이며, `.fy` 소스를 C11 백엔드(또는 일부 Linux 타깃의 LLVM 네이티브 백엔드, 실험적 `wasm32-unknown-emscripten` 브라우저 라이브러리 타깃)로 컴파일해 빌드합니다. 기본 콘솔 프로젝트 문법은 **`fairyc-language/23` (SDK `2.2.0`)**이며, `--template v4`로 선택형 **`fairyc-language/24`** 실행 계약을 쓸 수 있습니다.

**v4.43.0 정식 배포 범위는 컴파일러와 LSP입니다.** 독립 운영자 검증은 완료되지 않았으며 Brownie 운영 전환 검토는 보류 중입니다.

> **주의**: `v7.7.0` 버전이 나오기 전까지는 중요한 프로젝트에 사용하는 것을 권장하지 않습니다. `v7.0.0`이 릴리스되면 이전의 모든 릴리스와 하위 의존성은 제거됩니다.

## 어디부터 볼까요?

- **시작하기**: [소개](./start/introduction/) · [설치와 환경 준비](./start/installation/) · [첫 프로그램](./start/first-program/)
- **문법 배우기**: [변수, 타입, 연산자](./language/basics/) · [함수와 제어문](./language/control-flow-and-functions/) · [구조체, enum, switch](./language/structs-enums-and-errors/) · [배열, 슬라이스, 문자열 뷰](./language/arrays-and-slices/) · [소유권, 빌림, resource](./language/memory-and-resources/) · [모듈, 패키지, std](./language/modules-and-projects/)
- **예제**: [C 연동과 Win32 데스크톱 앱 입문](./examples/c-interop-and-win32/)
- **CLI와 지원 현황**: [CLI 사용법과 자주 만나는 오류](./cli/commands-and-errors/) · [현재 지원 범위와 제한 사항](./support/status-and-limits/)

## Brownie C와는 무엇이 다른가요?

Fairy C가 직접 실행 파일이나 OS 연동 프로그램을 만드는 **네이티브 언어**라면, **Brownie C**는 프로그램 안에 끼워 넣어 작은 규칙이나 바이트 검사만 안전하게 돌리는 **임베디드 언어**입니다. 실제로 Brownie C 컴파일러와 가상 머신 자체가 바로 이 Fairy C로 작성되고 있습니다.
