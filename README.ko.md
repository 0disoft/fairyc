# Fairy C

[English](README.md) | **한국어** | [Español](README.es.md) | [中文](README.zh.md) | [Français](README.fr.md) | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — 청록색 C 메달을 든 고양이 요정" width="540">
  </picture>
</p>

Fairy C(`.fy`)는 가비지 컬렉터나 무거운 런타임 없이 예측 가능한 메모리 소유권과 C 호출 비용 제어가 필요한 소형 네이티브 실행 파일 및 라이브러리를 위한 실험적 시스템 프로그래밍 언어입니다. 배포된 `fairyc` 컴파일러(`v4.38.0`)는 Go로 작성된 Stage 0 프로토타입으로, 검증된 프로그램을 C11로 변환한 뒤 시스템 C 툴체인으로 네이티브 바이너리를 빌드합니다.

**v4.38.0 정식 배포 범위는 컴파일러와 LSP입니다.** 독립 운영자 검증은 완료되지 않았으며 [Brownie 운영 전환 검토](VALIDATION.md#brownie-transition-review)는 보류 중입니다.

[문서](docs-site/src/content/docs/ko/index.md) ·
[언어 레퍼런스](docs/development/source-of-truth-language-and-backend.md) ·
[CLI 계약](docs/cli/stable-cli-contract-v0.md) ·
[릴리스](https://github.com/0disoft/fairyc/releases)

> [!WARNING]
> `v7.7.0` 버전이 나오기 전까지는 중요한 프로젝트에 사용하는 것을 권장하지 않습니다.
> `v7.0.0`이 릴리스되면 이전의 모든 릴리스와 하위 의존성은 제거됩니다.

## 지향점

Fairy C는 실용적인 시스템 개발을 위해 아래 원칙을 목표로 합니다([제품 개요](docs/product/00-product-brief.md) 참고).

- **작고 예측 가능한 실행 파일**: 가비지 컬렉터와 무거운 필수 런타임 없이, 메모리 할당과 정리(`resource`/`drop`)를 코드에 명시합니다.
- **빠른 컴파일·검증 루프**: `fairyc check`와 검증된 재사용(MIR, 네이티브 오브젝트·이미지, Wasm 링크 캐시)으로 수정 후 확인하는 시간을 줄이는 걸 지향합니다.
- **제한된 빌드 부산물**: Rust의 `target/`처럼 빌드할 때마다 큰 용량의 중간 산출물이 쌓이는 구조를 피하고, 작고 관리 가능한 빌드 출력·캐시 크기를 목표로 합니다([빌드 용량](#빌드-용량) 참고).
- **임베디드·저수준 환경 친화성**: 예측 가능한 메모리 레이아웃, 직접적인 `extern C` 연동, `riscv64-none-elf` 같은 베어메탈 타깃과 브라우저 `wasm32` 라이브러리 프로파일을 통해 자원이 제한된 환경에서도 쓸 수 있는 방향을 지향합니다.
- **디버그와 릴리스의 일관된 안전 검사**: 릴리스 빌드에서도 정수 오버플로·경계 검사 트랩을 조용히 끄지 않습니다.

*(위 항목은 설계 목표이며, 현재 Stage 0 프로토타입의 실제 지원 범위와 측정 조건은 아래 [빌드 용량](#빌드-용량)과 [상태 및 문서](#상태-및-문서)를 참고해 주세요.)*

## 한눈에 보기

- **명시적 자원 소유권**: `resource` 타입은 `drop { ... }` 블록을 가지며, 수동 `free()` 쌍에 의존하지 않고 살아 있는 값이 스코프를 벗어날 때 자동으로 정리 코드를 실행합니다.
- **컴파일 타임 빌림 검사**: 읽기 전용(`view T`) 또는 배타적 가변(`edit T`) 접근을 대여하며, 겹치는 변경 충돌이나 댕글링 참조를 컴파일 시점에 차단합니다.
- **검사된 산술과 명시적 오류 처리**: 정수 오버플로, 0으로 나누기, 범위 초과 접근은 조용히 래핑되지 않고 트랩되며, `result[T, E]`는 명시적으로 처리하거나 `try`로 전파해야 합니다. 단정밀도(`f32`) 산술 및 검사된 변환도 지원합니다(`v3.12`~`v3.14`).
- **명시적 기능 효과 태그**: 함수 시그니처에 `@effects(console)` 또는 `@effects(filesystem)` 같은 부수 효과를 명시합니다.
- **검증된 C ABI 경계**: `extern C` 소유권 계약(`@ffi_release`, `borrow`, `consume`, `retain`, `out owned`)으로 기존 C API를 호출하거나, `fairyc build-lib`으로 Fairy C 함수를 정적 라이브러리와 C 헤더로 내보낼 수 있습니다.
- [네이티브 메모리 연산](docs/language/0005-surface-syntax-v0.md#native-memory-operations)에서 원시 포인터, SIMD, Linux x86-64 인라인 어셈블리 예제를 볼 수 있습니다. `unsafe`에서도 소유권과 대여 검사는 유지되며 원시 포인터의 접근 범위와 수명은 개발자가 보장해야 합니다.

Go 기반 Stage 0 컴파일러는 C11, 일부 Linux 타깃의 LLVM 네이티브 백엔드, 그리고 실험적 `wasm32-unknown-emscripten` 브라우저 라이브러리 타깃(`v3.5`~`v4.38`, `Frames v2`와 언어 24 브라우저 동등성 포함)을 지원합니다. 고정 폭 벡터 지원 범위는 `fairyc capabilities --matrix --json`으로 확인할 수 있습니다.

[Fairy C · fairyc-language/23 · SDK 2.2.0](docs/language/0030-public-boundaries.md) · 선택형 [언어 24 실행 계약](docs/language/0031-execution-contracts.md) · [`std.scratch`](docs/language/0032-fixed-scratch.md) · [`std.engine`](docs/language/0033-engine-math.md) ([언어 22 안내](docs/language/0021-language-sdk.md))

```fairyc
use std.bytes
use std.io

@effects(console)
greet() -> i32 fails bytes.BufferError {
    var buf := try bytes.with_capacity(64)
    _: usize = try bytes.append(edit buf, b"Hello, Fairy C!\n")
    data := bytes.view(view buf)
    written := io.write_bytes(data) catch err {
        return 1
    }
    return 0
}

@effects(console)
main() -> i32 {
    code := greet() catch err {
        return 1
    }
    return code
}
```

*(참고: `buf`는 `bytes.Buffer` 리소스이므로 `greet()`가 반환될 때 자동으로 정리됩니다.)*

<a id="human-quickstart"></a>
## 빠른 시작

### 설치

<!-- published-release:start -->
Linux GNU AMD64 또는 Windows AMD64용 [v4.38.0 릴리스 및 SHA-256 사이드카](docs/ops/release.md#published-linux-and-windows-amd64-release)를 다운로드하세요. 압축을 풀기 전에 아카이브를 검증하고, 라이선스 파일을 실행 파일과 함께 보관한 뒤 `fairyc --release-version`을 실행해 설치된 버전을 확인하세요.
<!-- published-release:end -->

사전 빌드된 `fairyc`와 `fairyc-lsp` 바이너리는 런타임에 Go나 Bun을 필요로 하지 않습니다.

- **Windows (amd64)**: 네이티브 컴파일과 테스트를 위해 [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc)(*C++를 사용한 데스크톱 개발* 워크로드)를 설치하세요. WSL2는 필요하지 않습니다.
- **Linux (GNU amd64)**: 네이티브 빌드를 위해 GCC(권장) 또는 Clang을 설치하세요([Task Manager CLI 예제](examples/task_manager_cli/README.md) 참고).
- **소스 빌드(`v4.38.0`)**: [Windows 컴파일러 빌드 가이드](DEVELOPMENT.md#building-the-windows-compiler-binary) 또는 [기여 가이드](CONTRIBUTING.md)를 참고하세요.

호스트 C 툴체인 탐색 상태를 확인하려면 `fairyc doctor`를 실행하거나 [설치 스모크 가이드](docs/ops/release.md#local-installation-smoke)를 따르세요. 소스 검사(`fairyc check`)는 C 툴체인이 설치되어 있지 않아도 실행할 수 있습니다.

### 생성, 검사, 테스트 및 실행

`fairyc new`는 기존 디렉터리를 덮어쓰지 않고 기본 `v3`(`fairyc-language/23`) 시작 패키지(`fairy.toml`, `src/main.fy`, `tests/main.fy`, `README.md`, `.gitignore`)를 생성합니다.

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

Windows AMD64(Visual Studio 2022 17.11 이상)와 Linux AMD64 GCC에서는 `fairyc prepare --all`로 [네이티브 빌드·실행 잠금](docs/cli/command-contract.md#stable-build-policy)을 생성한 뒤 `fairyc build --locked` 또는 `fairyc run --locked`를 실행하세요(`--dry-run --json`을 붙이면 잠금 파일을 바꾸지 않고 변경 사항을 미리 확인할 수 있습니다).

언어 20 프로젝트는 `fairyc migrate --plan`으로 전환 계획을 확인하세요. 언어 22 프로젝트는 `--write` 전에 `fairyc migrate --from 2 --to 3 --check --json`으로 검증된 계약 차이를 확인하세요. 선택형 [언어 24 실행 계약](docs/language/0031-execution-contracts.md)을 쓰려면 `fairyc new`에 `--template v4`를 넘기거나 `fairyc migrate --from 3 --to 4 --check --json`을 실행하세요(공개 효과 비용 추가는 `--plan-effects --json`으로 검토한 뒤 `--write --accept-effects <sha256>`으로 적용합니다). `fairyc check --locked` 전에 먼저 `fairyc lock`을 실행해야 합니다. 자세한 내용은 [언어 21 전환 가이드](docs/adr/0577-language-21-ownership-and-explicit-locks.md)와 [언어 23 공개 경계 안내](docs/language/0030-public-boundaries.md)를 참고하세요. 테스트 식별자를 확인하려면 `fairyc test --list --json`을, 각 테스트를 격리된 네이티브 바이너리로 컴파일해 실행하려면 `--native`를 사용하세요.

`fairyc doctor --workspace --json`으로 소스, 도구 체인, 캐시, 오프라인 준비 상태를 점검할 수 있습니다. [검증된 빌드 기록(Reviewed builds)](docs/adr/0586-reviewed-build-evidence.md)은 승인된 소스 잠금을 바꾸지 않고 네이티브 입력 정보를 기록합니다.

## CLI 명령어

| 명령어 | 용도 |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | 콘솔(기본 `v3` / 언어 23, 선택형 `v4`는 언어 24, `v2`는 언어 22, `v1`은 언어 21) 또는 Win32 데스크톱 시작 패키지 생성 |
| `fairyc check [--locked]` | 잠금 파일 변경 없이 구문, 타입, 빌림, 효과 검사 |
| `fairyc check --locked --cache` | [패키지·모듈 편집 간 검증된 MIR 재사용](docs/adr/0581-module-and-nominal-mir-reuse.md) |
| `fairyc effects --json [--trace]` | [언어 24 실행 계약](docs/language/0031-execution-contracts.md) 비용(`alloc`, `wait`, `device`, `submit`)과 `E7103` 위반 추적 조회 |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | [Linux AMD64 GCC 및 Windows AMD64 MSVC 네이티브 빌드·실행·Linux 호스트 라이브러리 잠금 준비](docs/cli/command-contract.md#workspace-preparation) |
| `fairyc lock [--native]` | 소스와 선택적 네이티브 입력 정보를 `fairy.lock`에 기록 |
| `fairyc package-bundle export --v2 [--mixed-modules]` / `verify` / `import` / `build` | [범위 지정 서명자 확인, 일치하는 패키지·선택적 독립 모듈 재사용 및 빌드 증거 기록](docs/adr/0585-signed-package-bundles-v2.md) |
| `fairyc package-bundle export` / `import` | [서명된 패키지 캐시 기록을 오프라인으로 전달](docs/adr/0579-package-reuse-and-signed-bundles.md) |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | C 헤더 점검, 타깃별 ABI 바인딩 검증, 헤더 업그레이드 차이 분석 및 핸들 계약 제안 |
| `fairyc ffi-check <module> --header <header>` | [C 어댑터 선언](docs/adr/0582-ffi-contract-and-header-checks.md) 및 소유권 리포트 검사 |
| `fairyc ffi-wrap <module> [--results [--review <report.json>]] [--check <header>]` | C11 소유권 헬퍼 및 실패 인식 핸들 결과 코드 생성·검사 |
| `fairyc ownership-diff --contracts <dir> [candidate]` / `--callers` | 언어 23 `v7` 소유권 계약과 호출자별 호환성 점검 |
| `fairyc ownership-diff --templates <before> <after>` | [제네릭 시그니처와 반환 출처 비교](docs/adr/0584-generic-reuse-and-contract-review.md) |
| `fairyc ownership-diff <before> <after>` | 두 워크스페이스 간 [공개 소유권 계약 비교](docs/adr/0578-dependent-resources-and-ownership-review.md) |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | 포맷 검사 또는 자동 수정 미리보기 |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | 검토 기반 언어 24 전환 미리보기·적용(`--from 2 --to 3` 및 `--plan` 포함) |
| `fairyc build [--release] [--locked]` | `build/` 아래에 네이티브 실행 파일 컴파일(Linux AMD64 GCC 오브젝트 재사용, Windows AMD64 MSVC 이미지 재사용) |
| `fairyc build --plan \| --locked --cache --explain-cache[=v2] --timings` | 빌드 계획 조회 및 이미지 재사용·MIR 결정·네이티브 호출 내역을 stderr에 출력 |
| `fairyc run [--release] [--locked] [-- <args...>]` | 임시 네이티브 바이너리를 빌드·실행하고 표준 입력과 종료 코드 전달 |
| `fairyc test [--native] [--release] [--locked]` | 시맨틱 인터프리터 또는 격리된 네이티브 바이너리로 테스트 실행 |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | C에서 호출 가능한 정적 라이브러리 아카이브와 생성 헤더 빌드(Linux GNU AMD64 호스트 라이브러리는 `--host-library --locked [--release] --output <build/library.so>`) |
| `fairyc package [--locked] [--json]` | Windows 데스크톱 앱용 비서명 포터블 ZIP 빌드 및 검증 |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `layout` / `emit` / `profile` | 생성 코드, 디스패치 임계값, 최적화 리포트, 구조체/SoA 레이아웃, IR/어셈블리, PGO 프로파일 점검 |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | 내장 언어 메타데이터와 단독 실행 예제 오프라인 조회 |
| `fairyc capabilities --matrix --json` / `--frame-contract --json` | 백엔드, 고정 폭 벡터 및 브라우저 프레임 계약 지원 범위 조회 |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | 진단 코드 설명·수정 방법 출력 또는 소유권 경로 추적 |
| `fairyc doctor` / `fairyc targets` | 호스트 C 툴체인 설정 및 타겟 지원 현황 확인 |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | [실험적 브라우저 Wasm 라이브러리](docs/abi/wasm32-emscripten.md)(`--plan --frame-contract --frame-buffer-v2` 포함), TypeScript 선언 및 링크 캐시 빌드 |

*`fairyc experimental ...` 하위 명령은 불안정한 컴파일러 개발용 도구입니다. 짧은 별칭으로 `fyc`가 예약되어 있으나 아직 채택되지 않았습니다(`fc`는 사용하지 않음).*

## C 상호 운용성, 브라우저 WebAssembly 및 Windows 데스크톱 앱

- **자원 정리**: [SQLite](examples/sqlite_resource/README.md)(실패 인식 `results/` 포함), [zlib](examples/zlib_resource/README.md), [libpng](examples/libpng_resource/README.md) 예제에서 정상 호출, 획득 실패, 조기 반환, 다중 자원 소유권 검증(`bind --suggest-contracts`, `ffi-check --ownership-report --strict`)을 확인해 보세요.
- **의존 수명**: [공유 별칭 추적, 자식 자원 조기 해제, 에디터 소유권 검사](docs/adr/0583-dependent-cleanup-and-editor-ownership.md)를 지원합니다(`v3.25` 호출자 소유권 오버레이 포함).
- **C 상호 운용성**: `extern C`을 사용해 외부 C 함수와 동기식 호출 범위 내 비캡처 콜백을 가져오거나([C 콜백 상호 운용 예제](examples/c_interop_callback/README.md)), Windows amd64 및 Linux GNU amd64에서 [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build)으로 스칼라·레코드 ABI를 C 호출자용 정적 라이브러리로 내보낼 수 있습니다([설치된 C 소비자 검사](VALIDATION.md#local-release-candidate-checks) 참고).
- [SQLite 자원 관리 예제](examples/sqlite_resource/README.md)에서 정상 실행과 오류를 포함한 일곱 가지 경로의 연결·문장 해제 순서를 확인할 수 있습니다.
- [실제 파일 스캔 중 SQLite 소유권 추적](examples/sqlite_index/README.md#trace-ownership-during-a-real-scan)과 컴파일 타임 소유권 진단 두 가지를 직접 재현해 볼 수 있습니다.
- **브라우저 WebAssembly 및 `f32` (`v3.5`~`v4.38`, 실험적)**: [`wasm32-unknown-emscripten` 프로파일](docs/abi/wasm32-emscripten.md), [`f32` 산술](docs/adr/0605-f32-arithmetic.md), 검사된 JS/TypeScript 바인딩(`--bindings`), `Frames v2`(`--frame-buffer-v2`, [v3.40 노트](docs/ops/v3.40.0-notes.md)), 검증된 Wasm 링크 캐시(`--cache`), [Brownie Wasm 엔진](examples/brownie_engine/README.md)·[셀](examples/brownie_cells/README.md)·[런타임](examples/brownie_runtime/README.md) 예제를 살펴볼 수 있습니다.
- **Windows 데스크톱 앱**: `fairyc new my-tool --uid example.my-tool --template win32`로 독립형 Win32 시작 템플릿을 생성한 뒤, `cd my-tool`, `fairyc lock`, `fairyc check --locked`와 `fairyc package --json`으로 포터블 ZIP을 빌드·검증할 수 있습니다(Windows x64, MSVC, Windows SDK 필요). 자세한 내용은 [Win32 데스크톱 도구](tools/win32_app/README.md), [최소 Win32 GUI 예제](examples/win32_minimal/README.md), [Win32 비동기 작업 모듈](modules/win32_jobs/README.md)을 참고하세요.

## 빌드 용량

[Fairy 단독 `v3.29.0 · 2026-12-22` 스냅샷](docs/benchmarks/fairy-20261222/README.md)(`many-modules`, 모듈 16개, Ubuntu/amd64 `dev`, 컴파일러와 C 툴체인 제외)에서 20회의 연속 소스 수정 후 유지된 빌드 산출물과 캐시 합계는 **486.4 KiB**(`498,119`바이트)였습니다. 타 언어 비교와 측정 경계는 [벤치마크 방법론](docs/benchmarks/README.md) 및 [파일 검색 CLI 벤치마크](docs/benchmarks/file-search/README.md)를 참고하세요.

## 상태 및 문서

**[v4.38.0 · 릴리스 노트](docs/ops/v4.38.0-notes.md)** — [`riscv64-none-elf`](examples/rv64_board/README.md) · [`x86_64-none-elf`](examples/x86_64_board/README.md). 실험용 ELF 오브젝트만 생성합니다. 보드에 맞는 시작 코드와 링커 스크립트가 필요합니다.

[Apple Silicon 개발 프리뷰](docs/abi/apple-silicon-preview.md)는 별도의 macOS ARM64 타깃과 설치 확인 절차를 사용합니다.

이 저장소는 셀프 호스팅이나 프로덕션 컴파일러가 아닌 Stage 0 Go 프로토타입 컴파일러와 언어 계약을 관리합니다.

| 주제 | 문서 |
| --- | --- |
| 아키텍처 및 언어 규칙 | [ARCHITECTURE.md](ARCHITECTURE.md) · [언어 및 백엔드](docs/development/source-of-truth-language-and-backend.md) · [언어 23](docs/language/0030-public-boundaries.md) · [언어 24](docs/language/0031-execution-contracts.md) |
| 문서 및 진실의 원천 색인 | [docs/README.md](docs/README.md) · [진실의 원천](docs/development/source-of-truth.md) |
| CLI 계약 및 검증 | [안정 CLI 계약](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| 단계별 진행 현황 및 프로토타입 예제 | [단계별 현황](docs/development/phase-status.md) · [구현 현황](docs/development/implementation-status.md) · [프로토타입 사용법](docs/development/prototype-usage.md) |
| 기여 | [CONTRIBUTING.md](CONTRIBUTING.md) |

## 이슈 제보 및 보안

버그 제보와 피드백은 `fairyc --release-version`(또는 커밋 해시), OS 및 C 툴체인 버전, 최소 재현 코드, 기대 동작과 실제 동작, 컴파일러 진단 출력을 포함해 [GitHub Issues](https://github.com/0disoft/fairyc/issues)에 등록해 주세요.

공개 이슈에 자격 증명, 기밀 소스, 취약점 세부 정보를 올리지 마세요. 보안 문제는 메인테이너에게 직접 비공개로 제보해 주세요.

## 라이선스

프로젝트 소유 구성 요소에는 [Apache-2.0 WITH LLVM-exception](LICENSING.md)([LICENSE](LICENSE) · [LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION))이 적용됩니다(`editors/` 아래 에디터 패키지는 `Apache-2.0`). 적용 범위와 제3자 고지는 [LICENSING.md](LICENSING.md), [NOTICE](NOTICE), [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)를 참고하세요.
