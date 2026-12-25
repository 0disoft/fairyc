---
title: Estructuras, enums y switch
description: Aprende struct, enum, switch exhaustivo, result[T, E] y propagación de errores con fails/try/catch en Fairy C lenguaje 23.
---

Cuando los programas crecen más allá de unos cuantos enteros, querrás agrupar campos y modelar múltiples resultados de forma limpia. Fairy C combina `struct`, `enum`, `switch` exhaustivo y `result[T, E]` / `fails` / `try`.

## 1. Estructuras (`struct`)

Define un registro simple con `struct`. Añade `export` a los tipos y campos que quieras exponer fuera del módulo:

```fairyc
export struct Point {
    export x: i32
    export y: i32
}

demo() -> i32 {
    p := Point { x: 10, y: 32 }
    return p.x + p.y
}
```

Proporciona todos los campos en orden de declaración usando `campo: valor`.

## 2. Enums y enums compatibles con C

Usa `enum` para representar variantes mutuamente excluyentes, opcionalmente con campos inertes de carga útil:

```fairyc
enum ParseError {
    Empty
    InvalidByte {
        offset: u8
        byte: u8
    }
}
```

Cuando el tipo esperado se conoce por el contexto, construye variantes empezando con un punto: `.Empty` o `.InvalidByte { offset: 2, byte: 255 }`.

Para enums enteros simples con diseño de C dentro de registros `@repr(C)`, anota el tipo entero de C subyacente:

```fairyc
@repr(c.uint)
enum Status {
    Ready
    Busy
}
```

## 3. `switch` exhaustivo

`switch` te obliga a cubrir cada variante explícitamente. No existe fallthrough implícito al estilo de C.

```fairyc
code_of(err: ParseError) -> i32 {
    return switch (err) {
        case .Empty: { 1 }
        case .InvalidByte { offset: pos, byte: _ }: {
            (pos as i32) + 10
        }
    }
}
```

- Cada `case` requiere un bloque `{ ... }`.
- Los campos sin usar se pueden ignorar con `_`, y la expresión final permite que el propio `switch` devuelva un valor.

## 4. `result[T, E]`, `fails`, `try` y `catch`

En sintaxis name-first (lenguaje 22+), las funciones que pueden fallar declaran `-> T fails E`. Dentro del cuerpo, `return valor` construye `.ok(valor)` y `fail error` construye `.err(error)`:

```fairyc
add_one(input: result[i32, ParseError]) -> i32 fails ParseError {
    n := try input
    return n + 1
}
```

- **`try expr`**: propaga `.err(...)` inmediatamente a la función contenedora, o extrae `.ok(...)`.
- **`catch err { ... }`**: maneja un error directamente en la inicialización de un enlace (`v := fallible() catch err { return 1 }`). La llamada se evalúa una vez.
- **`option[T]`**: representa valores opcionales con `.some(valor)` o `.none`.

### Ignorar resultados explícitamente con `discard`

Ignorar un `result` sin manejarlo es un error de compilación (`E4101`). Si quieres descartarlo de forma intencional (o cualquier retorno marcado `@must_use`), reconócelo explícitamente con `discard`:

```fairyc
discard add_one(.err(.Empty))
```

---

- Anterior: [Funciones y flujo de control](../control-flow-and-functions/)
- Siguiente: [Arreglos, slices y vistas](../arrays-and-slices/)
