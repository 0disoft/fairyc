# Fairy C

[English](README.md) | **한국어** | [Español](README.es.md) | [中文](README.zh.md) | [Français](README.fr.md) | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — 청록색 C 메달을 든 고양이 요정" width="540">
  </picture>
</p>

Fairy C(`.fy`)는 가비지 컬렉터나 무거운 런타임 없이 예측 가능한 메모리 소유권과 C 호출 비용 제어가 필요한 소형 네이티브 실행 파일 및 라이브러리를 위한 실험적 시스템 프로그래밍 언어입니다. 현재 `fairyc` 컴파일러는 Go로 작성된 Stage 0 프로토타입으로, 검증된 프로그램을 C11로 변환한 뒤 시스템 C 툴체인으로 네이티브 바이너리를 빌드합니다.

[문서](docs-site/src/content/docs/ko/index.md) ·
[언어 레퍼런스](docs/development/source-of-truth-language-and-backend.md) ·
[CLI 계약](docs/cli/stable-cli-contract-v0.md) ·
[릴리스](https://github.com/0disoft/fairyc/releases)

## 한눈에 보기

- **명시적 자원 소유권**: `resource` 타입은 `drop { ... }` 블록을 가지며, 수동 `free()` 쌍에 의존하지 않고 살아 있는 값이 스코프를 벗어날 때 자동으로 정리 코드를 실행합니다.
- **컴파일 타임 빌림 검사**: 읽기 전용(`view T`) 또는 배타적 가변(`edit T`) 접근을 대여하며, 겹치는 변경 충돌이나 댕글링 참조를 컴파일 시점에 차단합니다.
- **검사된 산술과 명시적 오류 처리**: 정수 오버플로, 0으로 나누기, 범위 초과 접근은 조용히 래핑되지 않고 트랩되며, `result[T, E]`는 명시적으로 처리하거나 `try`로 전파해야 합니다.
- **명시적 기능 효과 태그**: 함수 시그니처에 `@effects(console)` 또는 `@effects(filesystem)` 같은 부수 효과를 명시합니다.
- **좁은 C ABI 경계**: `extern C`로 기존 C API를 호출하거나, `fairyc build-lib`으로 Fairy C 함수를 정적 라이브러리와 C 헤더로 내보낼 수 있습니다.
- [네이티브 메모리 연산](docs/language/0005-surface-syntax-v0.md#native-memory-operations)에서 원시 포인터, SIMD, Linux x86-64 인라인 어셈블리 예제를 볼 수 있습니다. `unsafe`에서도 소유권과 대여 검사는 유지되며 원시 포인터의 접근 범위와 수명은 개발자가 보장해야 합니다.

Go 기반 Stage 0 컴파일러는 C11과 일부 Linux 타깃의 LLVM 네이티브 백엔드를 지원합니다. 고정 폭 벡터 지원 범위는 `fairyc capabilities --matrix --json`으로 확인할 수 있습니다.

[Fairy C · fairyc-language/22 · SDK 2.2.0](docs/language/0021-language-sdk.md)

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
Linux GNU AMD64 또는 Windows AMD64용 [v2.95.0 릴리스 및 SHA-256 사이드카](docs/ops/release.md#published-linux-and-windows-amd64-release)를 다운로드하세요. 압축을 풀기 전에 아카이브를 검증하고, 라이선스 파일을 실행 파일과 함께 보관한 뒤 `fairyc --release-version`을 실행해 설치된 버전을 확인하세요.
<!-- published-release:end -->

사전 빌드된 `fairyc`와 `fairyc-lsp` 바이너리는 런타임에 Go나 Bun을 필요로 하지 않습니다.

- **Windows (amd64)**: 네이티브 컴파일과 테스트를 위해 [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc)(*C++를 사용한 데스크톱 개발* 워크로드)를 설치하세요. WSL2는 필요하지 않습니다.
- **Linux (GNU amd64)**: 네이티브 빌드를 위해 GCC(권장) 또는 Clang을 설치하세요([Task Manager CLI 예제](examples/task_manager_cli/README.md) 참고).
- **소스 빌드**: [Windows 컴파일러 빌드 가이드](DEVELOPMENT.md#building-the-windows-compiler-binary) 또는 [기여 가이드](CONTRIBUTING.md)를 참고하세요.

호스트 C 툴체인 탐색 상태를 확인하려면 `fairyc doctor`를 실행하거나 [설치 스모크 가이드](docs/ops/release.md#local-installation-smoke)를 따르세요. 소스 검사(`fairyc check`)는 C 툴체인이 설치되어 있지 않아도 실행할 수 있습니다.

### 생성, 검사, 테스트 및 실행

`fairyc new`는 기존 디렉터리를 덮어쓰지 않고 시작 패키지(`fairy.toml`, `src/main.fy`, `tests/main.fy`, `README.md`, `.gitignore`)를 생성합니다.

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

Windows AMD64에서 Visual Studio 2022 17.11 이상을 사용한다면 `fairyc prepare --all`로 MSVC 네이티브 잠금을 생성한 뒤 `fairyc build --locked` 또는 `fairyc run --locked`를 실행하세요.

언어 20 프로젝트는 `fairyc migrate --plan`으로 전환 계획을 확인하세요. v1.10부터 Linux AMD64 GCC에서 `fairyc prepare --all`로 개발 및 릴리스 빌드·실행에 필요한 잠금 정보를 한 번에 생성할 수 있습니다. `--dry-run --json`을 추가하면 파일을 변경하지 않고 결과를 확인합니다.

`fairy.lock`이 생성된 이후에는 `--locked`를 전달해 잠금 파일 일치를 강제할 수 있습니다(`fairyc check --locked`, `fairyc test --native --locked`, `fairyc test --locked`). 테스트 식별자를 확인하려면 `fairyc test --list --json`을, 각 테스트를 격리된 네이티브 바이너리로 컴파일해 실행하려면 `--native`를 사용하세요.

## CLI 명령어

| 명령어 | 용도 |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|win32>]` | 콘솔 또는 Win32 데스크톱 시작 패키지 생성 |
| `fairyc check [--locked]` | 잠금 파일 변경 없이 구문, 타입, 빌림, 효과 검사 |
| `fairyc lock` | 소스와 SDK 잠금 정보 갱신 |
| `fairyc doctor --workspace --json` | 소스·SDK·도구 체인·잠금·캐시 및 오프라인 복원 상태 확인 |
| `fairyc prepare --all` | Linux AMD64 GCC 및 Windows AMD64 MSVC에서 개발·릴리스 잠금 정보 준비 |
| `fairyc build [--release] [--locked]` | `build/` 아래에 네이티브 실행 파일 컴파일 |
| `fairyc run [--release] [--locked] [-- <args...>]` | 임시 네이티브 바이너리를 빌드·실행하고 표준 입력과 종료 코드 전달 |
| `fairyc test [--native] [--release] [--locked]` | 시맨틱 인터프리터 또는 격리된 네이티브 바이너리로 테스트 실행 |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | C에서 호출 가능한 정적 라이브러리 아카이브와 생성 헤더 빌드 |
| `fairyc package [--locked] [--json]` | Windows 데스크톱 앱용 비서명 포터블 ZIP 빌드 및 검증 |
| `fairyc explain <code>` | 진단 코드의 상세 설명과 수정 방법 출력 |
| `fairyc doctor` / `fairyc targets` | 호스트 C 툴체인 설정 및 타겟 지원 현황 확인 |

*`fairyc experimental ...` 하위 명령은 불안정한 컴파일러 개발용 도구입니다. 짧은 별칭으로 `fyc`가 예약되어 있으나 아직 채택되지 않았습니다(`fc`는 사용하지 않음).*

## C 상호 운용성과 Windows 데스크톱 앱

- **C 상호 운용성**: `extern C`을 사용해 외부 C 함수와 동기식 호출 범위 내 비캡처 콜백을 가져오거나([C 콜백 상호 운용 예제](examples/c_interop_callback/README.md)), Windows amd64 및 Linux GNU amd64에서 [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build)으로 스칼라·레코드 ABI를 C 호출자용 정적 라이브러리로 내보낼 수 있습니다([설치된 C 소비자 검사](VALIDATION.md#local-release-candidate-checks) 참고).
- [SQLite 자원 관리 예제](examples/sqlite_resource/README.md)에서 정상 실행과 오류를 포함한 일곱 가지 경로의 연결·문장 해제 순서를 확인할 수 있습니다.
- **Windows 데스크톱 앱**: `fairyc new my-tool --uid example.my-tool --template win32`로 독립형 Win32 시작 템플릿을 생성한 뒤, `cd my-tool`, `fairyc lock`, `fairyc check --locked`와 `fairyc package --json`으로 포터블 ZIP을 빌드·검증할 수 있습니다(Windows x64, MSVC, Windows SDK 필요). 자세한 내용은 [Win32 데스크톱 도구](tools/win32_app/README.md), [최소 Win32 GUI 예제](examples/win32_minimal/README.md), [Win32 비동기 작업 모듈](modules/win32_jobs/README.md)을 참고하세요.

## 빌드 용량

[Fairy 단독 `2026-11-03` 스냅샷](docs/benchmarks/fairy-20261103/README.md)(`many-modules`, 모듈 16개, Windows/amd64 `dev`, 컴파일러와 C 툴체인 제외)에서 20회의 연속 소스 수정 후 유지된 빌드 산출물과 캐시 합계는 **140.5 KiB**(`143,837`바이트)였습니다. 타 언어 비교와 측정 경계는 [벤치마크 방법론](docs/benchmarks/README.md) 및 [파일 검색 CLI 벤치마크](docs/benchmarks/file-search/README.md)를 참고하세요.

## 상태 및 문서

이 저장소는 셀프 호스팅이나 프로덕션 컴파일러가 아닌 Stage 0 Go 프로토타입 컴파일러와 언어 계약을 관리합니다.

| 주제 | 문서 |
| --- | --- |
| 아키텍처 및 언어 규칙 | [ARCHITECTURE.md](ARCHITECTURE.md) · [언어 및 백엔드](docs/development/source-of-truth-language-and-backend.md) |
| 문서 및 진실의 원천 색인 | [docs/README.md](docs/README.md) · [진실의 원천](docs/development/source-of-truth.md) |
| CLI 계약 및 검증 | [안정 CLI 계약](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| 단계별 진행 현황 및 프로토타입 예제 | [단계별 현황](docs/development/phase-status.md) · [구현 현황](docs/development/implementation-status.md) · [프로토타입 사용법](docs/development/prototype-usage.md) |
| 기여 | [CONTRIBUTING.md](CONTRIBUTING.md) |

## 이슈 제보 및 보안

버그 제보와 피드백은 `fairyc --release-version`(또는 커밋 해시), OS 및 C 툴체인 버전, 최소 재현 코드, 기대 동작과 실제 동작, 컴파일러 진단 출력을 포함해 [GitHub Issues](https://github.com/0disoft/fairyc/issues)에 등록해 주세요.

공개 이슈에 자격 증명, 기밀 소스, 취약점 세부 정보를 올리지 마세요. 보안 문제는 메인테이너에게 직접 비공개로 제보해 주세요.

## 라이선스

프로젝트 소유 구성 요소에는 [Apache-2.0](LICENSE)이 적용됩니다. 적용 범위와 제3자 고지는 [LICENSING.md](LICENSING.md) 및 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)를 참고하세요.
