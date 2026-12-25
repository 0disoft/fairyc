---
title: Primer programa
description: Crea tu primer paquete de Fairy C (lenguaje 23), lee el código generado y ejecuta comprobaciones, bloqueos, pruebas y compilaciones nativas.
---

Vamos a crear un paquete inicial de Fairy C, leer los archivos generados y ejecutarlo. Las plantillas de consola predeterminadas usan **`fairyc-language/23` (SDK `2.2.0`)**, que mantiene la sintaxis de lenguaje 22 y refuerza las fronteras públicas de propiedad C.

## 1. Crear un paquete nuevo

Elige un directorio vacío fuera del repositorio del compilador y ejecuta `fairyc new` con un `--uid` único:

```powershell
fairyc new hello-fairy --uid example.hello-fairy
cd hello-fairy
```

Esto genera cinco archivos: `fairy.toml`, `src/main.fy`, `tests/main.fy`, `.gitignore` y `README.md`.

Mira `fairy.toml`:

```toml
schema = "fairyc.manifest/v1"

[package]
uid = "example.hello-fairy"
name = "hello-fairy"
version = "0.1.0"
language = "fairyc-language/23"
source = "src"
```

Y mira `src/main.fy`. El lenguaje 22 omite declaraciones `module` y puntos y coma al final de línea:

```fairyc
export answer() -> i32 {
    return 77
}

main() -> i32 {
    return answer() - 77
}
```

Un breve repaso:

- `export answer() -> i32` coloca el tipo de retorno tras `->`, y `export` permite que otros módulos (como `tests/main.fy`) la llamen.
- `main() -> i32` es el punto de entrada. El `i32` que devuelva se convierte en el código de salida del proceso (`77 - 77` devuelve `0`).

> Los proyectos heredados en lenguaje 21 (`--template v1`) siguen usando `module main;`, `pub fn i32 answer()` y puntos y coma; usa `--template v2` para lenguaje 22 y `--template v4` para contratos de ejecución opcionales de lenguaje 24. Los nuevos paquetes de consola usan lenguaje 23 (`v3`) por defecto.

## 2. Comprobar sintaxis, tipos y bloquear explícitamente

```powershell
fairyc check
```

Salida esperada:

```text
check ok: 1 instance(s), 1 source file(s), 2 MIR function(s), lock unlocked
```

`fairyc check` no crea ni actualiza `fairy.lock`. Genera o actualiza `fairy.lock` de forma explícita con `fairyc lock`, y después pasa `--locked` para comprobar que el manifiesto y las fuentes no han cambiado:

```powershell
fairyc lock
fairyc check --locked
```

## 3. Ejecutar la prueba inicial

`tests/main.fy` ya incluye una prueba de ejemplo. Para añadir más pruebas después, marca funciones con `@test`:

```fairyc
use main as app

@test
answer_is_77() {
    assert(app.answer() == 77)
}
```

Ejecútala con:

```powershell
fairyc test --locked
```

Salida esperada:

```text
test tests::main::answer_is_77 ... ok
test result: ok. 1 passed; 0 failed; lock verified
```

Pasa `--native` (`fairyc test --native --locked`) si quieres compilar las pruebas en binarios nativos en lugar de ejecutarlas en el intérprete.

## 4. Preparar, ejecutar y compilar de forma nativa

En Linux AMD64 GCC y Windows AMD64 MSVC (Visual Studio 2022 17.11 o posterior), prepara los bloqueos nativos antes de usar `--locked` con `run` o `build`:

```powershell
fairyc prepare --all
```

Compila y ejecuta un binario nativo temporal:

```powershell
fairyc run --locked
```

Como `main()` devuelve `0`, el proceso termina limpiamente con estado de salida `0`. Para conservar el ejecutable compilado en `build/hello-fairy.exe` (Windows) o `build/hello-fairy` (Linux):

```powershell
fairyc build --release --locked
```

## Tropiezos frecuentes al empezar

- **Olvidar `--uid` en `fairyc new`**: `--uid` es obligatorio y necesita al menos dos segmentos en minúsculas kebab-case separados por un punto (como `example.hello-fairy`).
- **Letras mayúsculas en `name` o `uid`**: La validación del manifiesto solo permite minúsculas en kebab-case.
- **Ejecutar `--locked` antes de bloquear o justo después de editar `fairy.toml`**: `fairyc check` no actualiza `fairy.lock`; ejecuta primero `fairyc lock` (y `fairyc prepare --all` antes de `build`/`run` nativos con `--locked`).
- **Código de salida `6` en `build` o `run`**: No se encontró el compilador de C del sistema (MSVC + Windows SDK en Windows, o `gcc`/`clang` en Linux) o falló el enlazado. Ejecuta `fairyc doctor` para comprobar la detección de la cadena de herramientas.
