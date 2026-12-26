---
title: 설치와 환경 준비
description: v4.43.0 릴리스 아카이브를 설치하거나 소스에서 fairyc(4.43.0-dev)를 빌드하고 C 툴체인 연결을 확인하는 방법을 설명합니다.
---

GitHub Releases에서 **Linux GNU AMD64**와 **Windows AMD64**용 비서명 사전 빌드 아카이브(`v4.43.0`)를 받아 바로 사용할 수 있습니다. 이번 릴리스의 정식 배포 범위는 컴파일러와 LSP뿐이며, 독립 운영자 검증은 완료되지 않았습니다. 최신 `main` 브랜치(`4.43.0-dev`)를 직접 빌드해 쓸 수도 있습니다.

| 설치 방식 | 대응 버전 / 기준 | 포함 범위 및 권장 용도 |
| --- | --- | --- |
| **방법 A: 릴리스 아카이브** | `v4.43.0` (`2026-12-26`, 커밋 `68308e259`) | Go/Bun 없이 Linux GNU AMD64 또는 Windows AMD64에서 `fairyc`와 `fairyc-lsp`를 바로 쓸 때 |
| **방법 B: 소스 빌드** | `main` 소스 빌드 (`4.43.0-dev`) | `v4.43` 기능을 시험하거나 컴파일러 개발에 참여할 때 |

## 운영체제 C 컴파일러 준비 (공통)

문법·빌림 검사(`fairyc check`)와 인터프리터 테스트(`fairyc test`)는 C 컴파일러 없이도 실행되지만, 실제 네이티브 바이너리를 만드는 `build`, `run`, `test --native`에는 운영체제 C 툴체인이 필요합니다.

- **Windows (AMD64)**: Visual Studio 2022 17.11 이상 또는 Build Tools에서 *C++를 사용한 데스크톱 개발* 워크로드(**MSVC x64 C/C++ 컴파일러**와 **Windows SDK**)를 설치해 주세요. WSL2는 필요하지 않습니다.
- **Linux (GNU AMD64)**: `PATH`에서 `gcc`(권장) 또는 `clang`을 실행할 수 있어야 합니다.

## 방법 A: `v4.43.0` 사전 빌드 릴리스 아카이브 설치

[GitHub Releases (`v4.43.0`)](https://github.com/0disoft/fairyc/releases/tag/v4.43.0)에서 운영체제에 맞는 아카이브와 `.sha256` 파일을 내려받습니다.

- **Linux GNU AMD64**: `fairyc-linux-amd64-candidate.tar.gz` (SHA-256: `f901c0988f2c70fcc841449992121f6d0d856cf2917be93da9cbd7ae27a22b26`)
- **Windows AMD64**: `fairyc-windows-amd64-preview-candidate.zip` (SHA-256: `025afe95816253c16652d2331270bc1090c2eeda0e0056056be2eeaa1916f0ed`)

압축을 풀기 전에 체크섬을 확인하고, 라이선스 파일을 실행 파일과 같은 폴더에 둔 채 버전을 확인해 주세요.

```powershell
# Windows (PowerShell)
Get-FileHash .\fairyc-windows-amd64-preview-candidate.zip -Algorithm SHA256
Expand-Archive .\fairyc-windows-amd64-preview-candidate.zip -DestinationPath .\fairyc-v4.43.0
.\fairyc-v4.43.0\fairyc.exe --release-version
```

```bash
# Linux (bash)
sha256sum -c fairyc-linux-amd64-candidate.tar.gz.sha256
mkdir -p fairyc-v4.43.0 && tar -xzf fairyc-linux-amd64-candidate.tar.gz -C fairyc-v4.43.0
./fairyc-v4.43.0/fairyc --release-version
```

`fairyc --release-version`과 `fairyc-lsp --release-version` 모두 `v4.43.0`을 출력하면 정상입니다. 사전 빌드 바이너리는 런타임에 Go나 Bun을 필요로 하지 않습니다.

## 방법 B: 저장소 소스에서 최신 `fairyc` 빌드하기 (`main` / `4.43.0-dev`)

최신 `main` 브랜치를 직접 빌드하려면 **Git, Go, Bun**을 준비한 뒤 [fairyc GitHub 저장소](https://github.com/0disoft/fairyc)를 복제해 빌드합니다.

```bash
git clone https://github.com/0disoft/fairyc.git
cd fairyc
```

`fairyc` 저장소 루트 폴더에서 아래 명령을 실행합니다.

```powershell
bun tools/run-go.ts build -mod=readonly -trimpath -o build/fairyc.exe ./cmd/fairyc
```

Linux라면 파일 이름에서 `.exe`만 빼고 `-o build/fairyc`로 빌드하면 됩니다. 편하게 쓰려면 `build` 폴더를 `PATH`에 등록해 두세요.

## 잘 설치됐는지 확인하기

```powershell
fairyc --version
fairyc doctor
fairyc targets
```

`main` 소스 빌드(`4.43.0-dev`)에서 `--version`을 실행하면 다음과 비슷한 버전 정보가 출력됩니다(`compiler`, `revision`, `modified`는 체크아웃 상태에 따라 다릅니다).

```text
Fairy C Stage 0
product: 4.43.0-dev
compiler: development
sdk: fairyc-sdk-stdlib/0 2.0.0
language: fairyc-language/21
default console: fairyc-language/23 (SDK 2.2.0)
runtime: fairyc-runtime/0
revision: unknown
modified: unknown
```

`fairyc targets`를 실행해 보면 `x86_64-windows-msvc`와 `x86_64-linux-gnu` 항목 아래에 `supported: no`가 표시되는데, 설치가 잘못된 것은 아닙니다. 정식 사양 적합성 기준 전체가 끝나기 전까지 프로토타입 상태로 표시해 둔 것뿐이며, `fairyc doctor`에서 C 툴체인이 잡히면 바로 다음 장의 첫 프로그램을 빌드하고 실행할 수 있습니다.
