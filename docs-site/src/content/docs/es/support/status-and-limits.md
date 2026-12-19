---
title: Soporte actual y limitaciones
description: Qué funciona hoy en Stage 0 de Fairy C (v2.95.0), qué sigue incompleto y qué significa fairyc targets.
---

Fairy C es un **prototipo activo de compilador Stage 0**. Saber qué funciona hoy frente a lo que sigue en progreso ayuda a fijar expectativas realistas.

> **Referencia verificada**: `2026-12-19` · `v2.95.0` · commit [`abaea5ae`](https://github.com/0disoft/fairyc/commit/abaea5ae)

## Qué funciona hoy

- Versiones precompiladas sin firmar de `fairyc` y `fairyc-lsp` para **Linux GNU AMD64** y **Windows AMD64**, además de una vista previa de desarrollo independiente para Apple Silicon (`macOS ARM64`)
- Paquetes, dependencias locales por ruta `[workspace]`, bloqueo explícito (`fairy.toml`, `fairy.lock`, `fairyc lock`) y preparación de bloqueos nativos (`fairyc prepare --all`) en Linux AMD64 GCC y Windows AMD64 MSVC (Visual Studio 2022 17.11+)
- Reutilización de imágenes verificadas en Windows AMD64 MSVC, reutilización de objetos bloqueados en Linux AMD64 GCC y reutilización de MIR con `fairyc check --locked --cache`
- Backend C11 más un backend nativo LLVM para destinos Linux seleccionados (`fairyc capabilities --matrix --json` informa el soporte de vectores fijos)
- Propiedad de `resource` con limpieza automática (`drop` en lenguaje 22, `cleanup` en lenguaje 20/21), préstamos verificados (`view`/`edit` en lenguaje 22, `ref`/`ref mut` en lenguaje 20/21), vistas slice, vidas útiles dependientes (`@depends_on`) y `@effects(...)`
- Aritmética entera verificada y manejo explícito de errores (`T fails E` / `try` / `catch` en lenguaje 22; `Option<T>` / `Result<T, E>` / `?` en lenguaje 20/21)
- Interoperabilidad ABI de C consciente del destino (`@repr(C)`, `extern C`, callbacks síncronos en C, `fairyc bind --review | --suggest-contracts | --compare-header`, `ffi-check`, `ffi-wrap`, `build-lib` y ejemplos de SQLite/zlib/libpng/Win32)
- SDK Stage 0 integrado (`2.2.0` por defecto para `fairyc-language/22`; `2.0.0` para `fairyc-language/21`) y comandos de referencia sin conexión (`fairyc language --json`, `fairyc examples --list`)

Con MSVC + Windows SDK en Windows o GCC/Clang en Linux, puedes compilar y ejecutar herramientas de consola, bibliotecas de interoperabilidad C y ejemplos de Win32 dentro de este subconjunto. Ten en cuenta que `fairyc targets` actualmente imprime `supported: no` tanto para `x86_64-windows-msvc` como para `x86_64-linux-gnu` porque la conformidad formal con la especificación de destinos y la cobertura completa de la stdlib aún no han terminado.

## Limitaciones actuales

- **No es una cadena de herramientas universal terminada**: No se afirma cobertura completa de plataformas, compatibilidad arbitraria con C++ ni garantías generales de rendimiento.
- **Biblioteca estándar parcial**: No incluye runtimes asíncronos, clientes/servidores HTTP ni toolkits de GUI multiplataforma.
- **Sin registro remoto de paquetes**: No hay registro público; solo se admiten dependencias por ruta local y paquetes firmados sin conexión (`fairyc package-bundle`).
- **Restricciones del lenguaje**: Los genéricos se limitan a usos escalares o de plantillas restringidas, los callbacks y cierres que devuelven préstamos están restringidos (`E2104`, `E5104`), y `f32`/`f64` están pensados principalmente para diseños C con `@repr(C)` y funciones vectoriales o de núcleo seleccionadas.
