---
title: C 연동과 Win32 데스크톱 앱 입문
description: "@repr(C), extern C 소유권 계약, C 바인딩 검증 도구, Win32 예제(win32_minimal, win32_hash) 구성을 살펴봅니다."
---

기존 C 라이브러리나 Windows Win32 API를 불러 쓰고 싶을 때 Fairy C가 제공하는 연동 문법(언어 22와 공통인 이름 우선 언어 23 문법 기준)과 실제 예제 구성을 살펴보겠습니다.

## 1. C 연동의 핵심 문법 3가지

### `@repr(C)` — 구조체 메모리 배치 맞추기
Fairy C 컴파일러는 일반 구조체의 필드 배치를 임의로 바꿀 수 있습니다. C 함수와 구조체를 주고받으려면 `@repr(C)`를 붙여서 C와 똑같은 순서·정렬로 고정해야 합니다.

```fairyc
@repr(C)
export struct Observation {
    phase: u32
    error: u32
    exists: u32
}
```

### `extern C` 소유권 계약과 `unsafe { ... }`
C 쪽 함수를 선언할 때는 `extern C`를 쓰고, 언어 22에서는 원시 포인터 매개변수마다 `borrow`, `consume`, `retain`, `out owned` 같은 소유권 계약(또는 `@ffi_unchecked`)을 명시합니다. 실제 호출은 `unsafe { ... }` 블록으로 감쌉니다.

```fairyc
@effects(filesystem)
extern C hash_writer_drop(context: consume *void)

@effects(filesystem)
export resource Writer {
    handle: *void
    drop {
        unsafe { hash_writer_drop(self.handle) }
    }
}
```

이렇게 `resource`의 `drop` 안에 `unsafe` 해제를 감싸 두면, 바깥쪽 Fairy C 코드는 `unsafe` 없이 안전하게 자원을 쓸 수 있습니다.

C 쪽 심볼 이름이 Fairy C 함수 이름과 다르다면 `@link_name("c_symbol")`로 실제 링크 심볼을 지정합니다.

```fairyc
@link_name("strlen")
extern C c_strlen(text: borrow *const u8) -> usize
```

### C 헤더 분석·검증 도구와 다중 자원 예제
저장소에는 실제 C 라이브러리 소유권 해제 경로를 검증하는 세 가지 예제가 들어 있습니다.
- `examples/sqlite_resource` (언어 22 예제 포함: `examples/sqlite_resource/language22`)
- `examples/zlib_resource`
- `examples/libpng_resource` (`v2.93.0` 추가, 다중 리소스 소유권 검증)

C 헤더를 다룰 때는 아래 도구로 선언과 계약을 점검할 수 있습니다.

```sh
fairyc bind native/png_adapter.h --suggest-contracts
fairyc ffi-check image --header native/png_adapter.h --ownership-report --strict
fairyc bind native/png_adapter.h --review --compare-header baseline.h
```

## 2. Win32 앱 연결하기 (`fairy.windows.json`)

Windows 창 앱을 만들 때는 패키지 옆에 `fairy.windows.json` 파일을 두어 필요한 C 파일, 리소스(`.rc`), Windows 시스템 라이브러리(`user32.lib`, `gdi32.lib` 등)를 지정합니다.

```json
{
  "schema": "fairyc.windows-build/v1",
  "subsystem": "windows",
  "libraries": ["user32.lib", "gdi32.lib", "imm32.lib"],
  "sources": ["native/window.c", "native/ime.c"],
  "resources": ["native/app.rc"]
}
```

## 3. 실제 예제 1: `examples/win32_minimal`

작은 Win32 GUI 예제입니다. 역할을 절반씩 나누어 구현되어 있습니다.

- **C 브리지 (`native/window.c`, `native/ime.c`)**: Windows 창 생성, 메시지 루프, 한글 IME 처리, DPI API 담당
- **Fairy C (`src/main.fy`)**: DPI 배율에 맞춘 컨트롤 위치 계산(`on_size`, `on_dpi`), 키보드·Tab 이동(`on_key`, `on_tab`), 버튼 클릭 시 입력 텍스트 처리(`on_click`) 담당

```powershell
cd examples/win32_minimal
fairyc build --release
.\build\win32-minimal.exe
```

참고로 이 예제는 테스트용 파이프 진단 코드를 빼고 배포용 래퍼로 빌드해 본 기록(`windows-gui-slim-20261111`)에서 Windows x64 MSVC 릴리스 기준 Go CLI 빌드 `121,344`바이트, Authored CLI 빌드 `123,904`바이트(`121 KiB`)로 측정되었습니다(정적 CRT 포함, `USER32`/`GDI32`/`IMM32`/`KERNEL32` 사용).

## 4. 실제 예제 2: `examples/win32_hash` (Fairy Hash)

파일을 골라 SHA-256 해시를 계산하고 JSON 리포트를 저장하는 데스크톱 + CLI 앱입니다. `std.fs`, `std.bytes`, `std.process`, `std.io` 표준 모듈과 `native/*.c` Win32 브리지를 함께 사용하며, `main()`에는 `@effects(console, filesystem, clock)`이 붙어 있습니다.

```powershell
cd examples/win32_hash
fairyc build --release
.\build\win32-hash.exe --hash path\to\file
```

아이콘(`.ico`), 버전 정보(`VERSIONINFO`), 공용 컨트롤 매니페스트까지 포함한 `2026-11-13` Windows x64 릴리스(`--locked --release`) 포터블 빌드 기준 `FairyHash.exe` 크기는 `196,096`바이트(`191.5 KiB`)로 측정되었습니다(리소스 추가 전 빌드는 `188,416`바이트).

> 위 `121 KiB`, `191.5 KiB` 크기는 두 예제를 해당 Windows x64 MSVC 릴리스 조건과 C 브리지 구성으로 빌드했을 때의 구체적인 사례 수치일 뿐, 모든 Fairy C 프로그램이 항상 이 크기로 나온다는 뜻은 아닙니다.

## 5. Win32 앱 생성부터 ZIP 패키징까지 (`new --template win32` → `package`)

`--template win32`로 데스크톱 앱 프로젝트를 생성하고 `fairyc package`로 배포용 무서명 로컬 ZIP까지 만들 수 있습니다. (현재 Win32 스타터 템플릿은 `fairyc-language/21`을 생성하며, `build`와 `package` 단계에는 Windows x64와 MSVC 및 Windows SDK가 필요합니다.)

생성된 언어판 설정을 유지하세요. 언어판 23은 파일 작업의 자원 해제와 창 핸들의 소유권을 검증해야 하므로 매니페스트만 바꾸면 `fairyc check`가 실패합니다.

1. **프로젝트 생성**: `--template win32`로 기본 C 브리지, `fairy.windows.json`, `app.toml`, 기본 아이콘(`native/app.ico`), 리소스 스크립트(`native/app.rc`)가 포함된 스켈레톤을 만듭니다.

   ```powershell
   fairyc new my-tool --uid example.my-tool --template win32
   cd my-tool
   ```

2. **아이콘·버전·앱 정보 설정**:
   - **앱 이름·아이콘 (`app.toml`)**: `product_name`, `company_name`, `description`, `executable_name`, `icon = "native/app.ico"` 등을 편집해 원하는 아이콘 파일(상대 `.ico` 경로)과 제품 정보를 지정합니다.
   - **버전 (`fairy.toml`)**: `[package]` 아래 `version = "0.1.0"`이 실행 파일 `VERSIONINFO`와 패키징 버전에 반영됩니다.

   ```toml
   [app]
   product_name = "My Tool"
   company_name = "Example Co"
   description = "My Tool desktop utility"
   executable_name = "my-tool.exe"
   package_name = "my-tool"
   assembly_name = "example.my-tool"
   icon = "native/app.ico"
   ```

3. **잠금·검사·테스트·릴리스 빌드**:

   ```powershell
   fairyc lock
   fairyc check --locked
   fairyc test --locked --file tests/domain.fy
   fairyc prepare --all
   fairyc build --locked --release
   ```

4. **무서명 로컬 ZIP 생성 (`package`)**: `dist/` 아래에 체크섬과 검증 리포트를 포함한 로컬 ZIP 아카이브를 생성합니다.

   ```powershell
   fairyc package --locked --json
   ```
