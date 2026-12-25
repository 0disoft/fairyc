---
title: Arreglos, slices y vistas
description: Aprende arreglos fijos [N]T, vistas slice view []T / edit []T, rangos y diferencias entre str, []u8 y CStr en Fairy C lenguaje 23.
---

El código de sistemas trabaja continuamente con bloques contiguos de memoria. Fairy C separa los **arreglos de tamaño fijo** (cuya longitud se conoce en compilación) de las **vistas slice** (que prestan un rango de memoria sin copiarlo).

## 1. Arreglos fijos (`[N]T`)

En sintaxis name-first (lenguaje 22+), los tipos de arreglo se escriben `[Longitud]TipoElemento` (Stage 0 admite longitudes de `1` a `4096`):

```fairyc
scores: [3]i32 = [10, 20, 30]
var buffer: [16]u8 = [0 repeat 16]   // repetir 0 dieciséis veces

len: usize = scores.len              // 3 (usize)
first: i32 = scores[0]
buffer[1] = 65                       // mutable porque buffer es var
buffer[1] += 1                       // 66
```

- **Los índices son de tipo `usize`**: literales como `0` adoptan `usize` automáticamente en posición de índice.
- **Comprobación de límites siempre activa**: acceder a un índice `>= len` provoca inmediatamente un trap `bounds`.

Los `struct` que no son `@repr(C)` también pueden incrustar arreglos fijos como campos:

```fairyc
struct Packet {
    bytes: [8]u8
    length: usize
}
```

## 2. Vistas slice (`view []T`, `edit []T`)

Pasar un arreglo fijo por valor copia sus elementos. Cuando solo quieras leer o modificar en el sitio, toma prestada una vista slice:

```fairyc
first_byte(data: view []u8) -> u8 {
    if data.is_empty { return 0 }
    return data[0]
}

clear_head(data: edit []u8) {
    if data.len > 0 {
        data[0] = 0
    }
}

demo() -> u8 {
    var data: [4]u8 = [70, 97, 105, 114]
    clear_head(edit data)
    return first_byte(view data)
}
```

- **`view []T`**: vista de solo lectura con `.len`, `.is_empty` y lectura verificada `data[index]`.
- **`edit []T`**: vista mutable exclusiva cuando el almacenamiento subyacente es `var`.

### Cortado por rango (`arr[start..end]`)

Recorta una vista `view []u8` (o un arreglo con nombre) mediante rangos semiabiertos `start..end`:

```fairyc
full: view []u8 = b"Fairy C"
head: view []u8 = full[0..5]   // b"Fairy"
tail: view []u8 = full[6..]    // b"C"
all: view []u8 = full[..]      // toda la vista
```

Los rangos inválidos (`start > end` o `end > len`) disparan un trap `bounds` inmediatamente.

## 3. Comparación de literales de texto y bytes

| Literal | Tipo | Propósito |
| --- | --- | --- |
| `"Fairy"` | `view str` | Vista UTF-8 validada; expone longitud en bytes `.len` e `.is_empty` |
| `b"Fairy\xff"` | `view []u8` | Slice de bytes sin procesar; admite indexado `b[0]` y rangos `b[1..3]` |
| `c"Fairy"` | `view CStr` | Vista garantizada terminada en `\0` para API de C |

`view str` impide indexar bytes directamente con `s[0]` para no partir secuencias UTF-8. Cuando necesites bytes sin procesar, convierte explícitamente con `text.as_bytes(s)` (`use std.text`).

---

- Anterior: [Estructuras, enums y switch](../structs-enums-and-errors/)
- Siguiente: [Propiedad, préstamos y recursos](../memory-and-resources/)
