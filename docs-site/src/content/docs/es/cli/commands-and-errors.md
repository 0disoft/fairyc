---
title: Uso de la CLI y errores comunes
description: Comandos diarios de fairyc v4.38.0, códigos de salida y soluciones rápidas para errores comunes del compilador.
---

Aquí tienes una guía rápida de los comandos estables de la CLI `fairyc` y los errores de compilación más habituales al empezar.

## Comandos habituales

| Comando | Cuándo usarlo |
| --- | --- |
| `fairyc new <name> --uid <uid> [--template <console\|v1\|v2\|v3\|v4\|win32>]` | Crear un paquete de consola (`v3` / lenguaje 23 por defecto, `v4` opcional para lenguaje 24, `v2` para lenguaje 22, `v1` para lenguaje 21) o escritorio Win32 |
| `fairyc check [--locked] [--cache]` | Comprobar sintaxis, tipos, préstamos y efectos sin modificar `fairy.lock` |
| `fairyc effects --json [--trace]` | Inspeccionar costos de contratos de ejecución de lenguaje 24 (`alloc`, `wait`, `device`, `submit`) y trazas `E7103` |
| `fairyc lock [--native]` | Registrar explícitamente fuentes y entradas nativas opcionales en `fairy.lock` |
| `fairyc prepare [--host-library] [--release \| --all] [--dry-run] [--json]` | Preparar bloqueos nativos o de biblioteca host en Linux AMD64 GCC y Windows AMD64 MSVC |
| `fairyc build [--release] [--locked] [--cache] [--explain-cache[=v2]]` | Generar un ejecutable nativo en `build/` (`--release` optimiza) |
| `fairyc run [--release] [--locked] [-- <args...>]` | Compilar y ejecutar un binario temporal reenviando stdin y argumentos |
| `fairyc test [--native] [--release] [--locked]` | Ejecutar `tests/` en el intérprete o como binarios nativos aislados (`--native`) |
| `fairyc fmt --check [--workspace \| <file.fy>]` / `fairyc fix --preview` | Comprobar formato o previsualizar correcciones automáticas |
| `fairyc bind <header.h> --review \| --suggest-contracts \| --compare-header <base.h>` | Inspeccionar cabeceras C, validar enlaces ABI por destino y sugerir contratos de handles |
| `fairyc ffi-check <module> --header <header>` / `fairyc ffi-wrap <module> [--results]` | Comprobar adaptadores C e informes de propiedad, o generar ayudantes C11 |
| `fairyc build-lib --output <zip> --export <mod::fn=sym>` | Compilar una biblioteca estática y cabecera generada para consumidores en C (o `--host-library --locked [--release] --output <build/library.so>` en Linux GNU AMD64) |
| `fairyc package [--locked] [--json]` | Compilar un proyecto Win32 en modo release y validar un ZIP local sin firmar en `dist/` |
| `fairyc ownership-diff --contracts <dir> [cand]` / `--callers` / `<before> <after>` | Revisar contratos `v7` de lenguaje 23, compatibilidad por llamador o diferencias entre espacios de trabajo |
| `fairyc migrate --from 3 --to 4 --check [--json] \| --plan-effects --json \| --write [--accept-effects <sha256>]` | Previsualizar y aplicar migraciones revisadas a lenguaje 24 (también admite `--from 2 --to 3` y `--plan`) |
| `fairyc inspect [--reuse-loads \| --explain-dispatch]` / `package-bundle --v2 [--mixed-modules]` | Inspeccionar informes de dispatch/reutilización o intercambiar paquetes y módulos mixtos verificados |
| `fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc [--bindings] [--diagnostics-json] [--cache]` | Compilar bibliotecas Wasm experimentales (con `--plan --frame-contract --frame-buffer-v2`), declaraciones TypeScript y caché de enlazado |
| `fairyc language --json` / `fairyc examples --list \| --topic <name>` | Consultar metadatos de lenguaje 23 y ejemplos integrados sin conexión |
| `fairyc doctor [--workspace --json]` / `fairyc targets` | Inspeccionar cadena de herramientas C, caché, estado sin conexión y destinos |
| `fairyc explain <code>` / `fairyc explain ownership <file.fy>:<line>` | Ver detalles de un código de diagnóstico o trazar rutas de propiedad |

Usa estos comandos estables; los subcomandos `fairyc experimental ...` son herramientas internas de desarrollo del compilador.

## Códigos de salida de un vistazo

- **`0`**: Éxito (`run` también reenvía el valor de retorno de `main()` si no hay trap)
- **`2`**: Opciones o sintaxis de invocación incorrectas
- **`3`**: Error de compilación en el código `.fy` o el manifiesto
- **`5`**: Trampa en tiempo de ejecución (desbordamiento entero, división por cero, `assert` fallido)
- **`6`**: Compilador/enlazador C del host no encontrado o fallido
- **`7`**: Desajuste entre `fairy.toml` y `fairy.lock` (ejecuta `fairyc lock` o `fairyc prepare --all`)

## Errores comunes y cómo corregirlos

Ejecuta `fairyc explain <CODE>` para cualquier código que veas. Los más frecuentes son:

1. **`E1001` (variable sin inicializar)**: Escribe `var count: i32 = 0` en lugar de declarar una variable sin valor inicial.
2. **`E1006` / `E0009` (tipos mezclados o comparaciones encadenadas)**: Evita mezclar `usize` e `i32` directamente y escribe `(0 < x) && (x < 10)` en lugar de `0 < x < 10`.
3. **`E1101` (uso tras movimiento)**: Pasaste un `resource` con `move` e intentaste usarlo otra vez. Préstalo con `view` o `edit` si todavía lo necesitas.
4. **`E2101` (conflicto de préstamo)**: Modificaste o moviste una variable mientras un préstamo `view` seguía en uso más adelante. Termina de usar el préstamo antes de modificar.
5. **`E4101` (`result` ignorado)**: Maneja el `result` con `switch`, `try`, `catch` o un `discard` explícito.
6. **`E7102` (falta `@effects(...)`)**: Añade el efecto del callee (como `console` o `filesystem`) al atributo `@effects(...)` de tu función.
7. **`E7103` (violación de contrato de ejecución de lenguaje 24)**: Una entrada `[execution]` alcanzó un costo no permitido (`alloc`, `wait`, `device`, `submit`) o una operación desconocida. Ejecuta `fairyc effects --json --trace` para localizar la ruta.
