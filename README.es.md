# Fairy C

[English](README.md) | [한국어](README.ko.md) | **Español** | [中文](README.zh.md) | [Français](README.fr.md) | [हिन्दी](README.hi.md)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/fairyc-logo-horizontal-dark-v2.png">
    <img src="assets/brand/fairyc-logo-horizontal-v1.png" alt="Fairy C — un hada gato sosteniendo un medallón turquesa de C" width="540">
  </picture>
</p>

Fairy C (`.fy`) es un lenguaje de programación de sistemas experimental para ejecutables y bibliotecas nativos pequeños que requieren control predecible de la propiedad de memoria y del costo de llamadas a C, sin recolector de basura ni un entorno de ejecución pesado. El compilador `fairyc` actual es un prototipo Stage 0 escrito en Go que reduce programas verificados a C11 y compila binarios nativos con la cadena de herramientas C del sistema.

[Documentación](docs-site/src/content/docs/es/index.md) ·
[Referencia del lenguaje](docs/development/source-of-truth-language-and-backend.md) ·
[Contrato CLI](docs/cli/stable-cli-contract-v0.md) ·
[Lanzamientos](https://github.com/0disoft/fairyc/releases)

## De un vistazo

- **Propiedad explícita de recursos**: los tipos `resource` incluyen bloques `drop { ... }` que se ejecutan automáticamente cuando un valor vivo sale de ámbito, sin depender de pares manuales de `free()`.
- **Comprobación de préstamos en tiempo de compilación**: presta acceso de solo lectura (`view T`) o mutable exclusivo (`edit T`) evitando conflictos de mutación simultánea y referencias colgantes.
- **Aritmética verificada y errores explícitos**: el desbordamiento de enteros, la división por cero y los accesos fuera de límites provocan trampas en lugar de envolver en silencio, y `result[T, E]` exige manejo explícito o propagación con `try`.
- **Etiquetas explícitas de capacidades**: las funciones declaran efectos secundarios como `@effects(console)` o `@effects(filesystem)` en su firma.
- **Frontera ABI de C acotada**: llama a APIs de C existentes con `extern C`, o exporta funciones de Fairy C como biblioteca estática y cabecera C con `fairyc build-lib`.
- Las [operaciones de memoria nativa](docs/language/0005-surface-syntax-v0.md#native-memory-operations) incluyen punteros sin procesar, SIMD y ensamblador en línea para Linux x86-64. En código `unsafe`, debes garantizar los límites y la vida útil de los punteros. Se mantienen las comprobaciones de propiedad y préstamos.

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

*(Nota: `buf` es un recurso `bytes.Buffer` y se limpia automáticamente al retornar `greet()`.)*

<a id="human-quickstart"></a>
## Inicio rápido

### Instalación

<!-- published-release:start -->
Descarga la [versión v2.95.0 y los archivos SHA-256](docs/ops/release.md#published-linux-and-windows-amd64-release) para Linux GNU AMD64 o Windows AMD64. Verifica el archivo comprimido antes de extraerlo, conserva los archivos de licencia junto a los ejecutables y ejecuta `fairyc --release-version` para confirmar la versión instalada.
<!-- published-release:end -->

Los binarios precompilados `fairyc` y `fairyc-lsp` no requieren Go ni Bun en tiempo de ejecución:

- **Windows (amd64)**: instala [C++ Build Tools](https://learn.microsoft.com/en-us/cpp/overview/acquire-msvc) (carga de trabajo *Desarrollo para el escritorio con C++*) para compilación y pruebas nativas. No se requiere WSL2.
- **Linux (GNU amd64)**: instala GCC (preferido) o Clang para compilaciones nativas (consulta el [ejemplo Task Manager CLI](examples/task_manager_cli/README.md)).
- **Desde código fuente**: consulta [Compilación del compilador en Windows](DEVELOPMENT.md#building-the-windows-compiler-binary) o [Cómo contribuir](CONTRIBUTING.md).

Ejecuta `fairyc doctor` para comprobar la detección de la cadena de herramientas C del host, o sigue la [guía de prueba de instalación](docs/ops/release.md#local-installation-smoke). La comprobación de código fuente (`fairyc check`) funciona incluso sin una cadena de herramientas C instalada.

### Crear, comprobar, probar y ejecutar

`fairyc new` crea un paquete inicial (`fairy.toml`, `src/main.fy`, `tests/main.fy`, `README.md`, `.gitignore`) sin sobrescribir directorios existentes:

```text
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
fairyc check
fairyc lock
fairyc check --locked
fairyc test --locked
fairyc run
```

En Windows AMD64 con Visual Studio 2022 17.11 o posterior, ejecuta `fairyc prepare --all` para crear los bloqueos nativos de MSVC antes de usar `fairyc build --locked` o `fairyc run --locked`.

Pasa `--locked` después de generar `fairy.lock` para exigir coincidencia exacta con el archivo de bloqueo (`fairyc check --locked`, `fairyc test --native --locked`, `fairyc test --locked`). Ejecuta `fairyc test --list --json` para inspeccionar identidades de prueba, o `--native` para compilar y ejecutar cada prueba como un binario nativo aislado.

## Comandos CLI

| Comando | Propósito |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|win32>]` | Crea un paquete inicial de consola o escritorio Win32 |
| `fairyc check [--locked]` | Comprueba sintaxis, tipos, préstamos y efectos sin modificar `fairy.lock` |
| `fairyc lock` | Guarda las versiones de las fuentes en `fairy.lock` |
| `fairyc build [--release] [--locked]` | Compila un ejecutable nativo en `build/` |
| `fairyc run [--release] [--locked] [-- <args...>]` | Compila y ejecuta un binario nativo temporal reenviando stdin y código de salida |
| `fairyc test [--native] [--release] [--locked]` | Ejecuta pruebas en el intérprete semántico o como binarios nativos aislados |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | Compila un archivo de biblioteca estática y cabecera generada para consumidores en C |
| `fairyc package [--locked] [--json]` | Compila y verifica un ZIP portátil sin firmar para aplicaciones de escritorio en Windows |
| `fairyc explain <code>` | Muestra detalles y guía de corrección para un código de diagnóstico |
| `fairyc doctor` / `fairyc targets` | Inspecciona la cadena de herramientas C del host y el soporte de destinos |

*Los subcomandos `fairyc experimental ...` son herramientas inestables para desarrollo del compilador. El alias corto `fyc` está reservado para adopción futura (`fc` no se usa).*

## Interoperabilidad con C y aplicaciones de escritorio Windows

- **Interoperabilidad con C**: importa funciones externas de C y callbacks síncronos acotados por llamada sin captura mediante `extern C` (consulta el [ejemplo de interoperabilidad con callbacks en C](examples/c_interop_callback/README.md)), o exporta ABIs escalares y de registros para consumidores en C con [`fairyc build-lib`](docs/cli/command-contract.md#stable-c-static-library-build) en Windows amd64 y Linux GNU amd64 (consulta las [comprobaciones de consumidor en C instalado](VALIDATION.md#local-release-candidate-checks)).
- **Aplicaciones de escritorio Windows**: genera una plantilla Win32 independiente con `fairyc new my-tool --uid example.my-tool --template win32`, y compila y verifica un ZIP portátil con `cd my-tool`, `fairyc lock`, `fairyc check --locked` y `fairyc package --json` (requiere Windows x64 con MSVC y Windows SDK). Consulta las [herramientas de escritorio Win32](tools/win32_app/README.md), el [ejemplo mínimo de GUI Win32](examples/win32_minimal/README.md) y los [módulos de trabajos asíncronos Win32](modules/win32_jobs/README.md).

## Huella de compilación

En la [instantánea solo de Fairy del `2026-11-03`](docs/benchmarks/fairy-20261103/README.md) (`many-modules`, 16 módulos, Windows/amd64 `dev`, excluyendo compilador y cadena de herramientas C), las salidas de compilación retenidas más la caché midieron **140.5 KiB** (`143,837` bytes) tras 20 ediciones secuenciales de código fuente. Consulta la [metodología de referencia](docs/benchmarks/README.md) y la [comparativa CLI de búsqueda de archivos](docs/benchmarks/file-search/README.md) para ver comparaciones entre lenguajes y límites de medición.

## Estado y documentación

Este repositorio aloja el prototipo de compilador Stage 0 en Go y los contratos del lenguaje, no un compilador autoalojado ni de producción.

| Tema | Documento |
| --- | --- |
| Arquitectura y reglas del lenguaje | [ARCHITECTURE.md](ARCHITECTURE.md) · [Lenguaje y backend](docs/development/source-of-truth-language-and-backend.md) |
| Documentación e índice de fuentes de verdad | [docs/README.md](docs/README.md) · [Fuentes de verdad](docs/development/source-of-truth.md) |
| Contrato CLI y validación | [Contrato CLI estable](docs/cli/stable-cli-contract-v0.md) · [VALIDATION.md](VALIDATION.md) |
| Progreso por fases y ejemplos del prototipo | [Estado de fases](docs/development/phase-status.md) · [Estado de implementación](docs/development/implementation-status.md) · [Uso del prototipo](docs/development/prototype-usage.md) |
| Contribuir | [CONTRIBUTING.md](CONTRIBUTING.md) |

## Reporte de errores y seguridad

Abre reportes de errores y comentarios en [GitHub Issues](https://github.com/0disoft/fairyc/issues) indicando `fairyc --release-version` (o hash de commit), versión del sistema operativo y cadena de herramientas C, un ejemplo mínimo reproducible, comportamiento esperado frente al real y el diagnóstico del compilador.

No publiques credenciales, código confidencial ni detalles de vulnerabilidades en incidencias públicas; informa los problemas de seguridad directamente al mantenedor.

## Licencia

[Apache-2.0](LICENSE) para los componentes propiedad del proyecto. Consulta [LICENSING.md](LICENSING.md) y [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) para ver el alcance y los avisos de terceros.
