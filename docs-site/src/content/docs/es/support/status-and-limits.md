---
title: Soporte actual y limitaciones
description: Qué funciona hoy en Stage 0 de Fairy C (v4.38.0 publicada), qué sigue incompleto y qué significa fairyc targets.
---

Fairy C es un **prototipo activo de compilador Stage 0** bajo licencia `Apache-2.0 WITH LLVM-exception`. Saber qué funciona hoy frente a lo que sigue en progreso ayuda a fijar expectativas realistas.

> **Referencia verificada**: `2026-12-23` · `v4.38.0` publicada · commit [`972726047`](https://github.com/0disoft/fairyc/commit/9727260478b8cf284b676163b4e285edc2f6a7b2)

**[v4.38.0 · Notas de la versión](https://github.com/0disoft/fairyc/blob/main/docs/ops/v4.38.0-notes.md)** — `riscv64-none-elf` · `x86_64-none-elf`. Solo se generan objetos ELF experimentales. La placa requiere código de arranque y un script de enlace. **v4.38.0 cubre únicamente el compilador y el servidor LSP.** La verificación independiente por un operador está incompleta y la revisión de transición de Brownie sigue en espera.

> **Advertencia**: No se recomienda usar Fairy C en proyectos críticos antes de `v7.7.0`. Cuando se publique `v7.0.0`, todas las versiones anteriores y sus dependencias descendentes serán eliminadas.

## Qué funciona hoy

- Versiones precompiladas sin firmar (`v4.38.0`) de `fairyc` y `fairyc-lsp` para **Linux GNU AMD64** y **Windows AMD64**, además de una vista previa de desarrollo independiente para Apple Silicon (`macOS ARM64`)
- Paquetes, dependencias locales por ruta `[workspace]`, bloqueo explícito (`fairy.toml`, `fairy.lock`, `fairyc lock`) y preparación de bloqueos nativos (`fairyc prepare --all`, además de bibliotecas host en Linux GNU AMD64 con `prepare --host-library` / `build-lib --host-library --locked`) en Linux AMD64 GCC y Windows AMD64 MSVC (Visual Studio 2022 17.11+)
- Reutilización de imágenes verificadas en Windows AMD64 MSVC, reutilización de objetos bloqueados en Linux AMD64 GCC, reutilización de MIR (`fairyc check --locked --cache`), paquetes mixtos opcionales (`--v2 --mixed-modules`) y caché de enlazado Wasm
- Backend C11, backend nativo LLVM para destinos Linux seleccionados (`fairyc capabilities --matrix --json`) y destino experimental de biblioteca `wasm32-unknown-emscripten` con enlaces JS/TypeScript verificados, `Frames v2` (`--frame-buffer-v2`) y paridad de navegador en lenguaje 24 (`v3.5`–`v4.38`)
- Proyectos de consola por defecto `fairyc-language/23` con fronteras públicas C reforzadas (`@ffi_release`, evidencia de interfaz `v7`, `ownership-diff --contracts` / `--callers`, `migrate --from 2 --to 3 --check --json`)
- Contratos de ejecución opcionales `fairyc-language/24` (`--template v4`, `[execution]`, `alloc`/`wait`/`device`/`submit`, `fairyc effects --json --trace`, `E7103`, migración revisada `migrate --from 3 --to 4 --plan-effects --json` / `--accept-effects <sha256>`), además de `std.scratch` y `std.engine`
- Propiedad de `resource` con limpieza automática (`drop` en lenguaje 22–24, `cleanup` en lenguaje 20/21), préstamos verificados (`view`/`edit` en lenguaje 22–24, `ref`/`ref mut` en lenguaje 20/21), vistas slice, vidas útiles dependientes (`@depends_on`) y `@effects(...)`
- Aritmética entera verificada, aritmética y conversiones verificadas `f32` (`v3.12`–`v3.14`) y manejo explícito de errores (`T fails E` / `try` / `catch` en lenguaje 22–24; `Option<T>` / `Result<T, E>` / `?` en lenguaje 20/21)
- Interoperabilidad ABI de C consciente del destino (`@repr(C)`, `extern C`, callbacks síncronos en C, `fairyc bind`, `ffi-check`, `ffi-wrap --results`, `build-lib` y ejemplos de SQLite/zlib/libpng/Win32/Brownie Wasm)
- SDK Stage 0 integrado (`2.2.0` por defecto para `fairyc-language/22`–`24`; `2.0.0` para `fairyc-language/21`) y comandos de referencia sin conexión (`fairyc language --json`, `fairyc examples --list`)

Con MSVC + Windows SDK en Windows o GCC/Clang en Linux, puedes compilar y ejecutar herramientas de consola, bibliotecas de interoperabilidad C y ejemplos de Win32 dentro de este subconjunto. Ten en cuenta que `fairyc targets` actualmente imprime `supported: no` tanto para `x86_64-windows-msvc` como para `x86_64-linux-gnu` porque la conformidad formal con la especificación de destinos y la cobertura completa de la stdlib aún no han terminado.

## Limitaciones actuales

- **No es una cadena de herramientas universal terminada**: No se afirma cobertura completa de plataformas, compatibilidad arbitraria con C++ ni garantías generales de rendimiento.
- **Biblioteca estándar parcial**: No incluye runtimes asíncronos, clientes/servidores HTTP ni toolkits de GUI multiplataforma.
- **Sin registro remoto de paquetes**: No hay registro público; solo se admiten dependencias por ruta local y paquetes firmados sin conexión (`fairyc package-bundle`).
- **Restricciones del lenguaje y destinos**: Los genéricos se limitan a usos escalares o de plantillas restringidas, los callbacks y cierres que devuelven préstamos están restringidos (`E2104`, `E5104`), y `wasm32-unknown-emscripten` sigue siendo experimental y solo para bibliotecas.
