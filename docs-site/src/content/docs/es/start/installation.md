---
title: Instalación y configuración
description: Descarga la versión v4.43.0 o compila el compilador Stage 0 fairyc (4.43.0-dev) desde el código fuente y verifica tu cadena de herramientas C.
---

En GitHub Releases hay archivos precompilados sin firmar para **Linux GNU AMD64** y **Windows AMD64** (`v4.43.0`). Esta versión cubre únicamente el compilador y el servidor LSP; la verificación independiente por un operador está incompleta. También puedes compilar la rama `main` más reciente (`4.43.0-dev`) desde el código fuente.

| Método | Versión / referencia | Cuándo conviene |
| --- | --- | --- |
| **Opción A: Archivo de versión** | `v4.43.0` (`2026-12-26`, commit `68308e259`) | Usar `fairyc` y `fairyc-lsp` en Linux GNU AMD64 o Windows AMD64 sin Go ni Bun |
| **Opción B: Compilar desde fuente** | Compilación desde `main` (`4.43.0-dev`) | Probar cambios de `v4.43` o contribuir al compilador |

## Compilador de C del sistema (requisito común)

`fairyc check` y `fairyc test` en modo intérprete no invocan un compilador de C, pero `fairyc build`, `fairyc run` y `fairyc test --native` sí requieren una cadena de herramientas C nativa:

- **Windows (AMD64)**: Visual Studio 2022 17.11 o posterior / Build Tools (carga de trabajo *Desarrollo para el escritorio con C++*, con **compilador C/C++ MSVC x64** y **Windows SDK**). No se requiere WSL2.
- **Linux (GNU AMD64)**: `gcc` (preferido) o `clang` disponible en `PATH`.

## Opción A: Archivos precompilados de `v4.43.0`

Descarga el archivo y su `.sha256` correspondiente desde [GitHub Releases (`v4.43.0`)](https://github.com/0disoft/fairyc/releases/tag/v4.43.0):

- **Linux GNU AMD64**: `fairyc-linux-amd64-candidate.tar.gz` (SHA-256: `f901c0988f2c70fcc841449992121f6d0d856cf2917be93da9cbd7ae27a22b26`)
- **Windows AMD64**: `fairyc-windows-amd64-preview-candidate.zip` (SHA-256: `025afe95816253c16652d2331270bc1090c2eeda0e0056056be2eeaa1916f0ed`)

Verifica la suma de comprobación antes de extraer, conserva los archivos de licencia junto a los ejecutables y confirma la versión:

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

Tanto `fairyc --release-version` como `fairyc-lsp --release-version` deben imprimir `v4.43.0`. Los binarios precompilados no requieren Go ni Bun en tiempo de ejecución.

## Opción B: Compilar `fairyc` desde fuente (`main` / `4.43.0-dev`)

Para compilar la versión Stage 0 más reciente desde fuente, asegúrate de tener **Git, Go y Bun**, clona el [repositorio de fairyc en GitHub](https://github.com/0disoft/fairyc) y entra en la raíz del proyecto:

```bash
git clone https://github.com/0disoft/fairyc.git
cd fairyc
```

Desde la raíz del repositorio `fairyc`:

```powershell
bun tools/run-go.ts build -mod=readonly -trimpath -o build/fairyc.exe ./cmd/fairyc
```

En Linux, usa `-o build/fairyc`. Añade `build/` a tu `PATH` (o ejecuta `./build/fairyc.exe` directamente).

## Verificar la instalación y la cadena de herramientas C

Ejecuta `--version`, `doctor` y `targets`:

```powershell
fairyc --version
fairyc doctor
fairyc targets
```

Ejemplo de salida de `--version` para una compilación desde fuente (`4.43.0-dev`; `compiler`, `revision` y `modified` varían según tu copia local):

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

Al ejecutar `fairyc targets`, tanto `x86_64-windows-msvc` como `x86_64-linux-gnu` muestran `supported: no`. Eso simplemente refleja que la conformidad formal con la especificación aún está incompleta en Stage 0; tus compilaciones y ejecuciones locales estarán listas en cuanto `fairyc doctor` detecte tu cadena de herramientas de C.
