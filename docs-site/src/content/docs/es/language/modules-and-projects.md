---
title: Módulos, paquetes y std
description: Aprende módulos por ruta, importaciones use, visibilidad export, espacios de trabajo fairy.toml y los módulos std del SDK 2.2.0 en Fairy C lenguaje 23.
---

En cuanto dividas el código entre varios archivos o incorpores bibliotecas, usarás el sistema de módulos y paquetes de Fairy C. No hay archivos de cabecera (`#include`) ni macros del preprocesador de C.

## 1. Las rutas de archivo definen el nombre del módulo

La sintaxis name-first (lenguaje 22+) omite declaraciones `module` explícitas. La ruta bajo `source = "src"` define su nombre de módulo (`src/app/math.fy` → `app.math`):

```fairyc
export add(a: i32, b: i32) -> i32 {
    return a + b
}
```

Solo los elementos marcados con `export` son visibles para otros módulos.

## 2. Importaciones con `use`

Las sentencias `use` van al inicio del archivo. Si se omite `as alias`, el último segmento es el alias predeterminado (`use std.io` → `io`). Los alias `mem`, `mmio`, `cpu`, `simd` y `atomic` están reservados.

```fairyc
use app.math as math
use std.io

@effects(console)
main() -> i32 {
    v := math.add(70, 7)
    _ := io.write_i32(v) catch err {
        return 1
    }
    return 0
}
```

No se permiten importaciones comodín ni dependencias circulares entre módulos.

## 3. `fairy.toml`, espacios de trabajo y `fairy.lock`

Define paquetes y dependencias directas en `fairy.toml`:

```toml
schema = "fairyc.manifest/v1"

[package]
uid = "example.my-app"
name = "my-app"
version = "0.1.0"
language = "fairyc-language/23"
source = "src"

[workspace]
members = ["libs/answer"]

[dependencies.answer]
path = "libs/answer"
version = "0.1.0"
features = []
```

- Una sección raíz `[workspace]` permite gestionar varios paquetes juntos (`examples/workspace_quickstart` muestra esta organización).
- `fairyc check` nunca modifica `fairy.lock`. Ejecuta **`fairyc lock`** explícitamente para crear o actualizar el archivo de bloqueo, y usa `--locked` para exigir coincidencia.
- En Linux AMD64 GCC y Windows AMD64 MSVC, ejecuta `fairyc prepare --all` antes de `build` o `run` nativos con `--locked`.
- Los destinos de Windows que usan opciones adicionales del enlazador se emparejan con `fairy.windows.json`.

## 4. Módulos `std.*` integrados (SDK `2.2.0`)

El lenguaje 23 (`SDK 2.2.0`) incluye módulos estándar name-first:

| Módulo | Propósito | Funciones o tipos representativos |
| --- | --- | --- |
| `std.io` | E/S de consola (`@effects(console)`) | `write`, `write_i32`, `write_i64`, `write_u32`, `write_bytes`, `write_stderr` |
| `std.text` | Cadenas UTF-8 y utilidades `CString` | `validate_utf8`, `copy`, `append`, `as_bytes`, `from_buffer`, `into_buffer` |
| `std.bytes` | `Buffer` de bytes y ayudantes de slice | `empty`, `with_capacity`, `copy`, `len`, `equal`, `compare`, `decode_lower_hex` |
| `std.fs` | Sistema de archivos (`@effects(filesystem)`) | `open_read_utf8`, `create_truncate_utf8`, `File`, `FileError` |
| `std.num` | Análisis verificado y conversiones | `parse_i64_decimal`, `format_i64_decimal`, `u8_from_i64`, `usize_from_i64`, `i64_from_usize` |
| `std.process` | Argumentos del proceso | `arg_count`, `arg` |
| `std.alloc` | Interfaz explícita de arena | `Arena`, `create`, `error_status` |

Los módulos opcionales seleccionados por importación en SDK `2.2.0` son `std.vec`, `std.json`, `std.allocator`, `std.memory`, `std.search`, `std.numeric`, `std.simd`, `std.matcher`, `std.scratch` y `std.engine`.

---

- Anterior: [Propiedad, préstamos y recursos](../memory-and-resources/)
- Siguiente: [Interoperabilidad con C y Win32](../../examples/c-interop-and-win32/)
