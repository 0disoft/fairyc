# Fairy C

[English](README.md) | [한국어](README.ko.md) | **Español** | [中文](README.zh.md) | [Français](README.fr.md) | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — un hada gato sosteniendo un medallón turquesa de C" width="540">
  </picture>
</p>

Fairy C (`.fy`) es un lenguaje de programación de sistemas experimental para ejecutables y bibliotecas nativos pequeños que requieren control predecible de la propiedad de memoria y del costo de llamadas a C, sin recolector de basura ni un entorno de ejecución pesado. El compilador `fairyc` publicado (`v4.38.0`) es un prototipo Stage 0 escrito en Go que reduce programas verificados a C11 y compila binarios nativos con la cadena de herramientas C del sistema.

**v4.38.0 cubre únicamente el compilador y el servidor LSP.** La verificación independiente por un operador está incompleta. La [revisión de transición de Brownie](VALIDATION.md#brownie-transition-review) sigue en espera.

[Documentación](docs-site/src/content/docs/es/index.md) ·
[Referencia del lenguaje](docs/development/source-of-truth-language-and-backend.md) ·
[Contrato CLI](docs/cli/stable-cli-contract-v0.md) ·
[Lanzamientos](https://github.com/0disoft/fairyc/releases)

> [!WARNING]
> No se recomienda usar Fairy C en proyectos críticos antes de `v7.7.0`.
> Cuando se publique `v7.0.0`, todas las versiones anteriores y sus dependencias descendentes serán eliminadas.

## Objetivos de diseño

Fairy C busca ser un lenguaje práctico para programación de sistemas con estas prioridades (consulta [Product Brief](docs/product/00-product-brief.md)):

- **Binarios pequeños y predecibles**: sin recolector de basura ni entorno de ejecución pesado obligatorio; la asignación y la limpieza (`resource`/`drop`) quedan explícitas en el código.
- **Ciclo rápido de edición, verificación y compilación**: agilizar la iteración con `fairyc check` y reutilización verificada de MIR, objetos/imágenes nativos y enlaces Wasm.
- **Artefactos de compilación acotados**: evitar acumular grandes directorios intermedios como `target/` en Rust, manteniendo salidas y cachés pequeñas y manejables (consulta [Huella de compilación](#huella-de-compilación)).
- **Orientado a entornos embebidos y de bajo nivel**: diseños predecibles, interoperabilidad directa con `extern C`, destinos bare-metal como `riscv64-none-elf` y perfiles de biblioteca `wasm32` para navegador en entornos con recursos limitados.
- **Comprobaciones de seguridad coherentes**: no desactivar en silencio las trampas de desbordamiento entero ni de límites en compilaciones release.

*(Son objetivos de diseño. El alcance actual de Stage 0 y los límites de medición se describen en [Huella de compilación](#huella-de-compilación) y [Estado y documentación](#estado-y-documentación).)*

## De un vistazo

- **Propiedad explícita de recursos**: los tipos `resource` incluyen bloques `drop { ... }` que se ejecutan automáticamente cuando un valor vivo sale de ámbito, sin depender de pares manuales de `free()`.
- **Comprobación de préstamos en tiempo de compilación**: presta acceso de solo lectura (`view T`) o mutable exclusivo (`edit T`) evitando conflictos de mutación simultánea y referencias colgantes.
- **Aritmética verificada y errores explícitos**: el desbordamiento de enteros, la división por cero y los accesos fuera de límites provocan trampas en lugar de envolver en silencio, y `result[T, E]` exige manejo explícito o propagación con `try`. También admite aritmética `f32` (binary32) y conversiones verificadas (`v3.12`–`v3.14`).
- **Etiquetas explícitas de capacidades**: las funciones declaran efectos secundarios como `@effects(console)` o `@effects(filesystem)` en su firma.
- **Fronteras ABI de C verificadas**: llama a APIs de C existentes con contratos de propiedad `extern C` (`@ffi_release`, `borrow`, `consume`, `retain`, `out owned`), o exporta funciones de Fairy C como biblioteca estática y cabecera C con `fairyc build-lib`.
- Las [operaciones de memoria nativa](docs/language/0005-surface-syntax-v0.md#native-memory-operations) incluyen punteros sin procesar, SIMD y ensamblador en línea para Linux x86-64. En código `unsafe`, debes garantizar los límites y la vida útil de los punteros. Se mantienen las comprobaciones de propiedad y préstamos.

El compilador Go Stage 0 admite C11, un backend nativo LLVM para destinos Linux seleccionados y un destino experimental de biblioteca WebAssembly para navegador `wasm32-unknown-emscripten` (`v3.5`–`v4.38`, con `Frames v2` y paridad de navegador en lenguaje 24). Usa `fairyc capabilities --matrix --json` para consultar el soporte de vectores fijos.

[Fairy C · fairyc-language/23 · SDK 2.2.0](docs/language/0030-public-boundaries.md) · [contratos de ejecución de lenguaje 24](docs/language/0031-execution-contracts.md) (opcional) · [`std.scratch`](docs/language/0032-fixed-scratch.md) · [`std.engine`](docs/language/0033-engine-math.md) ([referencia de lenguaje 22](docs/language/0021-language-sdk.md))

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

*(Nota: `buf` es un recurso `bytes.Buffer` y se limpia automáticamente al retornar `greet()`.)*

<a id="human-quickstart"></a>
## Inicio rápido

### Instalación

<!-- published-release:start -->
Descarga la [versión v4.38.0 y los archivos SHA-256](docs/ops/release.md#published-linux-and-windows-amd64-release) para Linux GNU AMD64 o Windows AMD64. Verifica el archivo comprimido antes de extraerlo, conserva los archivos de licencia junto a los ejecutables y ejecuta `fairyc --release-version` para confirmar la versión instalada.
<!-- published-release:end -->

Los binarios precompilados `fairyc` y `fairyc-lsp` no requieren Go ni Bun en tiempo de ejecución:

- **Windows (amd64)**: instala [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc) (carga de trabajo *Desarrollo para el escritorio con C++*) para compilación y pruebas nativas. No se requiere WSL2.
- **Linux (GNU amd64)**: instala GCC (preferido) o Clang para compilaciones nativas (consulta el [ejemplo Task Manager CLI](examples/task_manager_cli/README.md)).
- **Desde código fuente (`v4.38.0`)**: consulta [Compilación del compilador en Windows](DEVELOPMENT.md#building-the-windows-compiler-binary) o [Cómo contribuir](CONTRIBUTING.md).

Ejecuta `fairyc doctor` para comprobar la detección de la cadena de herramientas C del host, o sigue la [guía de prueba de instalación](docs/ops/release.md#local-installation-smoke). La comprobación de código fuente (`fairyc check`) funciona incluso sin una cadena de herramientas C instalada.

### Crear, comprobar, probar y ejecutar

`fairyc new` crea un paquete inicial (`fairy.toml`, `src/main.fy`, `tests/main.fy`, `README.md`, `.gitignore`) usando `v3` (`fairyc-language/23`) por defecto sin sobrescribir directorios existentes:

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

En Windows AMD64 (Visual Studio 2022 17.11 o posterior) y Linux AMD64 GCC, ejecuta `fairyc prepare --all` para crear los [bloqueos nativos de compilación y ejecución](docs/cli/command-contract.md#stable-build-policy) antes de usar `fairyc build --locked` o `fairyc run --locked` (añade `--dry-run --json` para previsualizar los cambios sin escribir el archivo de bloqueo).

Para un proyecto en lenguaje 20, comienza con `fairyc migrate --plan`. Para un proyecto en lenguaje 22, ejecuta `fairyc migrate --from 2 --to 3 --check --json` para revisar las diferencias de contrato verificadas antes de `--write`. Para activar los [contratos de ejecución de lenguaje 24](docs/language/0031-execution-contracts.md), pasa `--template v4` a `fairyc new`, o ejecuta `fairyc migrate --from 3 --to 4 --check --json` (y revisa los costos públicos propuestos con `--plan-effects --json` antes de `--write --accept-effects <sha256>`). Ejecuta siempre `fairyc lock` antes de `check --locked`. Consulta la [guía de migración a lenguaje 21](docs/adr/0577-language-21-ownership-and-explicit-locks.md) y las [fronteras públicas de lenguaje 23](docs/language/0030-public-boundaries.md). Ejecuta `fairyc test --list --json` para inspeccionar identidades de prueba, o `--native` para compilar y ejecutar cada prueba como un binario nativo aislado.

Usa `fairyc doctor --workspace --json` para inspeccionar fuentes, cadena de herramientas, caché y disponibilidad sin conexión. Las [compilaciones revisadas](docs/adr/0586-reviewed-build-evidence.md) registran entradas nativas sin modificar el bloqueo de fuentes aprobado.

## Comandos CLI

| Comando | Propósito |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | Crea un paquete de consola (`v3` / lenguaje 23 por defecto, `v4` opcional para lenguaje 24, `v2` para lenguaje 22, `v1` para lenguaje 21) o escritorio Win32 |
| `fairyc check [--locked]` | Comprueba sintaxis, tipos, préstamos y efectos sin modificar `fairy.lock` |
| `fairyc check --locked --cache` | [Reutiliza MIR verificado entre ediciones de paquetes y módulos](docs/adr/0581-module-and-nominal-mir-reuse.md) |
| `fairyc effects --json [--trace]` | Inspecciona costos de [contratos de ejecución de lenguaje 24](docs/language/0031-execution-contracts.md) (`alloc`, `wait`, `device`, `submit`) y trazas `E7103` |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | [Prepara bloqueos nativos de compilación, ejecución o biblioteca host en Linux](docs/cli/command-contract.md#workspace-preparation) en Linux AMD64 GCC y Windows AMD64 MSVC |
| `fairyc lock [--native]` | Registra fuentes y entradas nativas opcionales en `fairy.lock` |
| `fairyc package-bundle export --v2 [--mixed-modules]` / `verify` / `import` / `build` | [Verifica firmantes con ámbito, reutiliza paquetes o módulos independientes opcionales y registra evidencia](docs/adr/0585-signed-package-bundles-v2.md) |
| `fairyc package-bundle export` / `import` | [Transfiere registros firmados de caché de paquetes sin conexión](docs/adr/0579-package-reuse-and-signed-bundles.md) |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | Inspecciona cabeceras C, verifica enlaces ABI por destino, compara actualizaciones de cabeceras y sugiere contratos de handles |
| `fairyc ffi-check <module> --header <header>` | [Comprueba declaraciones de adaptadores C](docs/adr/0582-ffi-contract-and-header-checks.md) e informes de propiedad |
| `fairyc ffi-wrap <module> [--results [--review <report.json>]] [--check <header>]` | Genera o comprueba ayudantes de propiedad C11 y resultados de handles conscientes de fallos |
| `fairyc ownership-diff --contracts <dir> [candidate]` / `--callers` | Revisa contratos de propiedad `v7` de lenguaje 23 y compatibilidad por llamador |
| `fairyc ownership-diff --templates <before> <after>` | Compara [firmas genéricas y orígenes de retorno](docs/adr/0584-generic-reuse-and-contract-review.md) |
| `fairyc ownership-diff <before> <after>` | Compara [contratos públicos de propiedad](docs/adr/0578-dependent-resources-and-ownership-review.md) entre dos espacios de trabajo |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | Comprueba el formato o previsualiza correcciones automáticas |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | Previsualiza y aplica migraciones revisadas a lenguaje 24 (también admite `--from 2 --to 3` y `--plan`) |
| `fairyc build [--release] [--locked]` | Compila un ejecutable nativo en `build/` (reutiliza objetos sin cambios en Linux AMD64 GCC e imágenes verificadas en Windows AMD64 MSVC) |
| `fairyc build --plan \| --locked --cache --explain-cache[=v2] --timings` | Planifica compilaciones e informa en stderr la reutilización de imágenes, decisiones MIR y llamadas nativas |
| `fairyc run [--release] [--locked] [-- <args...>]` | Compila y ejecuta un binario nativo temporal reenviando stdin y código de salida |
| `fairyc test [--native] [--release] [--locked]` | Ejecuta pruebas en el intérprete semántico o como binarios nativos aislados |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | Compila un archivo de biblioteca estática y cabecera generada para consumidores en C (o usa `--host-library --locked [--release] --output <build/library.so>` para bibliotecas host en Linux GNU AMD64) |
| `fairyc package [--locked] [--json]` | Compila y verifica un ZIP portátil sin firmar para aplicaciones de escritorio en Windows |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `layout` / `emit` / `profile` | Inspecciona código generado, umbrales de dispatch, informes de optimización, diseños struct/SoA, IR/ensamblador y perfiles PGO |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | Consulta metadatos del lenguaje y programas de ejemplo integrados sin conexión |
| `fairyc capabilities --matrix --json` / `--frame-contract --json` | Consulta el soporte de backends, vectores fijos y contratos de fotogramas para navegador |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | Muestra detalles de diagnóstico o traza rutas de propiedad |
| `fairyc doctor` / `fairyc targets` | Inspecciona la cadena de herramientas C del host y el soporte de destinos |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | [Compila bibliotecas Wasm experimentales para navegador](docs/abi/wasm32-emscripten.md) (incluye `--plan --frame-contract --frame-buffer-v2`), declaraciones TypeScript y caché de enlazado |

*Los subcomandos `fairyc experimental ...` son herramientas inestables para desarrollo del compilador. El alias corto `fyc` está reservado para adopción futura (`fc` no se usa).*

## Interoperabilidad con C, WebAssembly y aplicaciones de escritorio Windows

- **Limpieza de recursos**: prueba [SQLite](examples/sqlite_resource/README.md) (incluido `results/` consciente de fallos), [zlib](examples/zlib_resource/README.md) y [libpng](examples/libpng_resource/README.md) con llamadas exitosas, adquisición fallida, retornos tempranos y verificación de propiedad de múltiples recursos (`bind --suggest-contracts` y `ffi-check --ownership-report --strict`).
- **Vidas útiles dependientes**: [rastrea alias compartidos, cierra recursos hijos anticipadamente e inspecciona la propiedad en el editor](docs/adr/0583-dependent-cleanup-and-editor-ownership.md) (con superposiciones de propiedad del llamador en `v3.25`).
- **Interoperabilidad con C**: importa funciones externas de C y callbacks síncronos acotados por llamada sin captura mediante `extern C` (consulta el [ejemplo de interoperabilidad con callbacks en C](examples/c_interop_callback/README.md)), o exporta ABIs escalares y de registros para consumidores en C con [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) en Windows amd64 y Linux GNU amd64 (consulta las [comprobaciones de consumidor en C instalado](VALIDATION.md#local-release-candidate-checks)).
- Sigue una conexión y sentencia a través de siete rutas en el [recorrido de propiedad de SQLite](examples/sqlite_resource/README.md).
- [Rastrea la propiedad de SQLite durante un escaneo de archivos](examples/sqlite_index/README.md#trace-ownership-during-a-real-scan) y reproduce dos diagnósticos de propiedad en tiempo de compilación.
- **WebAssembly en navegador y `f32` (`v3.5`–`v4.38`, experimental)**: explora el [perfil `wasm32-unknown-emscripten`](docs/abi/wasm32-emscripten.md), la [aritmética `f32`](docs/adr/0605-f32-arithmetic.md), enlaces JS/TypeScript verificados (`--bindings`), `Frames v2` (`--frame-buffer-v2`, [notas v3.40](docs/ops/v3.40.0-notes.md)), caché de enlazado Wasm (`--cache`) y los ejemplos de [motor](examples/brownie_engine/README.md), [celdas](examples/brownie_cells/README.md) y [runtime](examples/brownie_runtime/README.md) de Brownie en Wasm.
- **Aplicaciones de escritorio Windows**: genera una plantilla Win32 independiente con `fairyc new my-tool --uid example.my-tool --template win32`, y compila y verifica un ZIP portátil con `cd my-tool`, `fairyc lock`, `fairyc check --locked` y `fairyc package --json` (requiere Windows x64 con MSVC y Windows SDK). Consulta las [herramientas de escritorio Win32](tools/win32_app/README.md), el [ejemplo mínimo de GUI Win32](examples/win32_minimal/README.md) y los [módulos de trabajos asíncronos Win32](modules/win32_jobs/README.md).

## Huella de compilación

En la [instantánea solo de Fairy del `v3.29.0 · 2026-12-22`](docs/benchmarks/fairy-20261222/README.md) (`many-modules`, 16 módulos, Ubuntu/amd64 `dev`, excluyendo compilador y cadena de herramientas C), las salidas de compilación retenidas más la caché midieron **486.4 KiB** (`498,119` bytes) tras 20 ediciones secuenciales de código fuente. Consulta la [metodología de referencia](docs/benchmarks/README.md) y la [comparativa CLI de búsqueda de archivos](docs/benchmarks/file-search/README.md) para ver comparaciones entre lenguajes y límites de medición.

## Estado y documentación

**[v4.38.0 · Notas de la versión](docs/ops/v4.38.0-notes.md)** — [`riscv64-none-elf`](examples/rv64_board/README.md) · [`x86_64-none-elf`](examples/x86_64_board/README.md). Solo se generan objetos ELF experimentales. La placa requiere código de arranque y un script de enlace.

La [vista previa de desarrollo para Apple Silicon](docs/abi/apple-silicon-preview.md) utiliza un destino macOS ARM64 separado y su propia comprobación de instalación.

Este repositorio aloja el prototipo de compilador Stage 0 en Go y los contratos del lenguaje, no un compilador autoalojado ni de producción.

| Tema | Documento |
| --- | --- |
| Arquitectura y reglas del lenguaje | [ARCHITECTURE.md](ARCHITECTURE.md) · [Lenguaje y backend](docs/development/source-of-truth-language-and-backend.md) · [Lenguaje 23](docs/language/0030-public-boundaries.md) · [Lenguaje 24](docs/language/0031-execution-contracts.md) |
| Documentación e índice de fuentes de verdad | [docs/README.md](docs/README.md) · [Fuentes de verdad](docs/development/source-of-truth.md) |
| Contrato CLI y validación | [Contrato CLI estable](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| Progreso por fases y ejemplos del prototipo | [Estado de fases](docs/development/phase-status.md) · [Estado de implementación](docs/development/implementation-status.md) · [Uso del prototipo](docs/development/prototype-usage.md) |
| Contribuir | [CONTRIBUTING.md](CONTRIBUTING.md) |

## Reporte de errores y seguridad

Abre reportes de errores y comentarios en [GitHub Issues](https://github.com/0disoft/fairyc/issues) indicando `fairyc --release-version` (o hash de commit), versión del sistema operativo y cadena de herramientas C, un ejemplo mínimo reproducible, comportamiento esperado frente al real y el diagnóstico del compilador.

No publiques credenciales, código confidencial ni detalles de vulnerabilidades en incidencias públicas; informa los problemas de seguridad directamente al mantenedor.

## Licencia

[Apache-2.0 WITH LLVM-exception](LICENSING.md) ([LICENSE](LICENSE) · [LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION)) para los componentes propiedad del proyecto (los paquetes de editor bajo `editors/` usan `Apache-2.0`). Consulta [LICENSING.md](LICENSING.md), [NOTICE](NOTICE) y [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) para ver el alcance y los avisos de terceros.
