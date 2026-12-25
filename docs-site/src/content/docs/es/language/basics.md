---
title: Variables, tipos y operadores
description: Aprende enlaces := y var, const en compilación, tipos escalares y de vista, literales, aritmética verificada y conversiones explícitas as en Fairy C lenguaje 23.
---

El lenguaje 23 (compartiendo la sintaxis name-first introducida en lenguaje 22) utiliza **declaraciones con el nombre primero**. Las sentencias terminan con salto de línea, llave de cierre (`}`) o fin de archivo; no se usan puntos y coma. Las líneas pueden continuar tras un operador binario.

## 1. Enlaces inmutables (`:=`), variables mutables (`var`) y `const`

Usa `:=` (o `nombre: T = valor`) para enlaces que no reasignarás y `var` para variables mutables.

```fairyc
limit: i32 = 100          // no se puede reasignar después
var count: i32 = 0        // se puede actualizar con count = 1
auto_inferred := 77       // el tipo puede omitirse si es claro
```

- **Inicialización obligatoria**: No se permite declarar una variable sin valor, eliminando lecturas no inicializadas.
- **Sin sombreado (shadowing)**: Una variable local no puede ocultar otra variable local visible en el mismo ámbito.
- **La inmutabilidad solo impide reasignar**: Puedes transferir (`move`) la propiedad de un `resource` aunque no use `var`.

Para constantes y funciones en tiempo de compilación a nivel de módulo, usa `const` y comprueba invariantes con `static_assert(...)`:

```fairyc
const square(n: i32) -> i32 {
    return n * n
}

const MAX_RETRY: i32 = square(2) + 3
static_assert(MAX_RETRY == 7)
```

Se admiten comentarios de línea `//`, comentarios de documentación `///` y comentarios de bloque anidados `/* ... */`.

## 2. Tipos básicos y literales

| Categoría | Tipos | Notas |
| --- | --- | --- |
| Enteros con signo | `i8`, `i16`, `i32`, `i64`, `isize` | `i32` para enteros generales, `i64` para 64 bits |
| Enteros sin signo | `u8`, `u16`, `u32`, `u64`, `usize` | `u8` para bytes, `usize` para índices y longitudes |
| Booleano | `bool` | `true`, `false` (nunca se mezcla con enteros) |
| Punto flotante | `f32`, `f64` | Aritmética y conversiones verificadas `f32` (`v3.12`–`v3.14`), campos `@repr(C)` y rutas vectoriales/de núcleo |
| Escalares ABI de C | `c.int`, `c.uint`, `c.size_t`, ... | Usados al declarar funciones `extern C` |
| Vistas de texto y bytes | `view str`, `view CStr`, `view []u8` | Cadenas UTF-8, cadenas C terminadas en `\0`, slices de bytes |

Los literales admiten separadores (`_`), hexadecimal (`0x`), binario (`0b`) y tres formas de texto/bytes:

```fairyc
million: i32 = 1_000_000
mask: u32 = 0xff_00_aa
bits: u8 = 0b1010_0101

text: view str = "Hola Fairy"  // vista de cadena UTF-8
raw: view []u8 = b"PK\x03\x04" // literal slice de bytes
title: view CStr = c"Window"   // vista C terminada en \0
```

Stage 0 no incluye literales de carácter (`'a'`) ni sufijos numéricos (`10u32`). Los tipos se determinan mediante anotación explícita o expectativa contextual.

## 3. Operadores y aritmética verificada

Están integrados los operadores aritméticos (`+`, `-`, `*`, `/`, `%`), bit a bit (`~`, `&`, `|`, `^`, `<<`, `>>`) y asignaciones compuestas (`+=`, `-=`, `*=`, `/=`, `%=`, `<<=`, `>>=`, `&=`, `^=`, `|=`). (No existen `++`, `--` ni `? :`.)

```fairyc
var x: u8 = 250
x += 10 // A diferencia de C (que envuelve a 4), ¡se detiene con trap!
```

- **Desbordamiento y división por cero detienen la ejecución**: el desbordamiento entero, subdesbordamiento sin signo, división por cero y desplazamientos fuera de rango detienen el programa de forma segura.
- **Sin comparaciones encadenadas**: escribe `(0 < x) && (x < 10)` en lugar de `0 < x < 10` (`E0009`).
- **Las condiciones exigen `bool`**: no puedes escribir `if count`; usa siempre una comparación explícita como `if count != 0`.

## 4. Conversiones explícitas (`as`)

Los tipos enteros distintos nunca se mezclan implícitamente. Usa `as` para conversiones de ampliación que no pierdan valor:

```fairyc
byte_val: u8 = 40
a: i32 = byte_val as i32      // u8 -> i32
b: u32 = byte_val as u32      // u8 -> u32
c: usize = b as usize         // u32 -> usize
```

Actualmente `as` seguro cubre ampliaciones sin pérdida (`u8 -> i32/u32/usize`, `u32 -> usize` e `i32 <-> c.int` en destinos con `c.int` de 32 bits). Para conversiones de reducción o cambio de signo (como `usize -> i32`), usa los ayudantes verificados de `std.num`.

---

Siguiente: [Funciones y flujo de control](../control-flow-and-functions/)
