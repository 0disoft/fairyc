---
title: Interoperabilidad con C y aplicaciones Win32
description: Llama a funciones de C con @repr(C) y contratos de propiedad extern C, usa verificadores de enlaces C y explora win32_minimal y win32_hash.
---

Cuando quieras reutilizar bibliotecas C existentes o llamar directamente a las API de Windows Win32, Fairy C ofrece primitivas explícitas de diseño C y funciones externas (en sintaxis name-first de lenguaje 23, compartida con lenguaje 22).

## 1. Tres piezas clave de interoperabilidad con C

### `@repr(C)` para fijar el diseño de estructuras
Normalmente el compilador puede reordenar los campos de una estructura. Añade `@repr(C)` al compartir una estructura con C para mantener el orden y alineación exactos:

```fairyc
@repr(C)
export struct Observation {
    phase: u32
    error: u32
    exists: u32
}
```

### Contratos de propiedad `extern C` y `unsafe { ... }`
Declara funciones externas con `extern C`, anotando cada parámetro de puntero sin procesar con `borrow`, `consume`, `retain` u `out owned` (o `@ffi_unchecked`). Poner la llamada `unsafe` dentro del bloque `drop` de un `resource` mantiene seguro el resto del código Fairy C:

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

Cuando el símbolo exportado en C difiera del nombre en Fairy C, añade `@link_name("c_symbol")`:

```fairyc
@link_name("strlen")
extern C c_strlen(text: borrow *const u8) -> usize
```

### Verificación de cabeceras y ejemplos de propiedad multirrecurso
El repositorio incluye tres recorridos de limpieza de recursos C:
- `examples/sqlite_resource` (con versión en lenguaje 22 bajo `examples/sqlite_resource/language22`)
- `examples/zlib_resource`
- `examples/libpng_resource` (añadido en `v2.93.0` para verificar propiedad multirrecurso)

Puedes inspeccionar cabeceras y verificar contratos de enlace con:

```sh
fairyc bind native/png_adapter.h --suggest-contracts
fairyc ffi-check image --header native/png_adapter.h --ownership-report --strict
fairyc bind native/png_adapter.h --review --compare-header baseline.h
```

## 2. Configuración del puente Win32 (`fairy.windows.json`)

Los ejemplos de escritorio usan `fairy.windows.json` (`fairyc.windows-build/v1`) para enlazar archivos C, recursos `.rc` y bibliotecas de Windows:

```json
{
  "schema": "fairyc.windows-build/v1",
  "subsystem": "windows",
  "libraries": ["user32.lib", "gdi32.lib", "imm32.lib"],
  "sources": ["native/window.c", "native/ime.c"],
  "resources": ["native/app.rc"]
}
```

## 3. Ejemplo 1: `examples/win32_minimal`

Una GUI Win32 mínima que separa la fontanería del sistema operativo de la lógica de aplicación:

- **Puente C (`native/window.c`, `native/ime.c`)**: creación de ventana, bucle de mensajes Win32, composición IME y APIs de DPI/fuentes.
- **Fairy C (`src/main.fy`)**: diseño escalado por DPI (`on_size`, `on_dpi`), manejo de teclado/Tab (`on_key`, `on_tab`) y procesamiento de texto (`on_click`).

```powershell
cd examples/win32_minimal
fairyc build --release
.\build\win32-minimal.exe
```

En la medición `windows-gui-slim-20261111` (quitando auxiliares opcionales de prueba y manteniendo CRT estática e importaciones DLL de Windows), el binario release en Windows x64 MSVC midió `121,344` bytes con la CLI Go y `123,904` bytes (`121 KiB`) con la CLI escrita en Fairy C.

## 4. Ejemplo 2: `examples/win32_hash` (Fairy Hash)

Una utilidad de integridad SHA-256 combinada de escritorio y CLI (`--hash <file> [report]`) que une `std.fs`, `std.bytes`, `std.process`, `std.io` y `@effects(console, filesystem, clock)` con un puente C ligero (`native/window.c`, `native/reader.c`, `native/writer.c`).

```powershell
cd examples/win32_hash
fairyc build --release
.\build\win32-hash.exe --hash path\to\file
```

En la compilación release bloqueada en Windows x64 del `2026-11-13` (`--locked --release`, incrustando `.ico` de 9 tamaños, `VERSIONINFO` y manifiesto Common Controls v6), `FairyHash.exe` midió `196,096` bytes (`191.5 KiB`; `188,416` bytes antes de incrustar esos recursos).

> Estas medidas de `121 KiB` y `191.5 KiB` corresponden a esas compilaciones concretas en Windows x64 MSVC con CRT estática y puentes C; no representan una garantía general para todo binario de Fairy C.

## 5. Flujo completo de app Win32 (`new --template win32` → `package`)

Puedes crear un proyecto de escritorio Win32, personalizar su icono y versión, compilar el ejecutable release y empaquetar un ZIP portátil sin firmar. (La plantilla Win32 actual genera un proyecto `fairyc-language/21`, y compilar/empaquetar requiere Windows x64, MSVC y Windows SDK.)

Conserva la versión de lenguaje generada. La versión 23 exige verificar la liberación de recursos de archivos y la propiedad de los identificadores de ventana. Cambiar solo el manifiesto hace que falle `fairyc check`.

1. **Crear el proyecto Win32**: genera `fairy.toml`, `app.toml`, `fairy.windows.json`, `native/app.ico`, `native/app.rc` y fuentes/pruebas iniciales.

   ```powershell
   fairyc new my-tool --uid example.my-tool --template win32
   cd my-tool
   ```

2. **Configurar icono, marca y versión**:
   - **Icono y marca (`app.toml`)**: edita `product_name`, `company_name`, `description`, `executable_name` e `icon = "native/app.ico"` (ruta `.ico` relativa al proyecto).
   - **Versión (`fairy.toml`)**: define `[package] version = "0.1.0"`, que alimenta `VERSIONINFO` y los metadatos del paquete.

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

3. **Bloquear, comprobar, probar y compilar en modo release**:

   ```powershell
   fairyc lock
   fairyc check --locked
   fairyc test --locked --file tests/domain.fy
   fairyc prepare --all
   fairyc build --locked --release
   ```

4. **Crear y validar el ZIP portátil (`package`)**: genera un archivo local sin firmar y un informe de verificación en `dist/`.

   ```powershell
   fairyc package --locked --json
   ```
