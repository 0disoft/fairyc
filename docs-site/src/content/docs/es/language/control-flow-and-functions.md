---
title: Funciones y flujo de control
description: Aprende declaraciones de funciones, genéricos, expresiones if, bucles for unificados y defer en Fairy C lenguaje 23.
---

Ahora que las variables y operadores están claros, veamos funciones y flujo de control en lenguaje 23 (compartiendo la sintaxis name-first de lenguaje 22). Las funciones usan `nombre(parámetros) -> TipoRetorno` y todos los bucles comparten la palabra clave `for`.

## 1. Funciones

Omitir `-> TipoRetorno` declara una función sin valor de retorno (equivalente a `void`).

```fairyc
clamp(value: i32, minimum: i32, maximum: i32) -> i32 {
    if value < minimum { return minimum }
    if value > maximum { return maximum }
    return value
}

log_step() {
    // las funciones sin tipo de retorno pueden omitir return
}
```

A diferencia de Rust, **las funciones que devuelven valor no retornan implícitamente su última expresión**. Escribe siempre `return valor`.

### Indicación `@inline`

Las funciones auxiliares no genéricas pueden llevar `@inline` para permitir la expansión en línea:

```fairyc
@inline
export combine(a: i32, b: i32) -> i32 {
    return a + b
}
```

## 2. Funciones genéricas (`[T]`)

Las funciones pueden declarar parámetros de tipo en `[T]` y pasar argumentos concretos en la llamada mediante `@[i32]`:

```fairyc
pick_first[T](first: T, second: T) -> T {
    return first
}

demo_generic() -> i32 {
    return pick_first@[i32](77, 0)
}
```

- Los argumentos de tipo se especializan en tiempo de compilación.
- El lenguaje 23/22 también admite `struct Box[T]`, `resource Box[T]` y dimensiones constantes (`[const N: usize]`).
- Nota: los cierres acotados `fn i32(i32)` por captura de valor de lenguaje 20/21 no están cubiertos por completo en la superficie name-first.

## 3. `if / else` como expresiones

Los paréntesis alrededor de la condición `if` son opcionales en sintaxis name-first (lenguaje 22+). Si cada rama termina con una expresión de valor, `if` se evalúa directamente a un valor:

```fairyc
score: i32 = 85
grade: i32 = if score >= 90 {
    1
} else if score >= 80 {
    2
} else {
    3
}
```

Todas las ramas deben producir exactamente el mismo tipo.

## 4. Bucles `for` unificados

El lenguaje 23/22 usa `for` para bucles condicionales, bucles de rango semiabierto e iteración sobre colecciones:

```fairyc
// Bucle condicional (reemplaza while)
var n: i32 = 0
for n < 5 {
    n += 1
}

// Bucle de rango semiabierto (0 <= i < 10, i es usize)
var sum: usize = 0
for i in 0..10 {
    if i == 3 { continue }
    if i == 8 { break }
    sum += i
}

// Iteración sobre arreglo o vista (copia cada elemento)
items: [4]i32 = [10, 20, 30, 40]
var total: i32 = 0
for item in items {
    total += item
}
```

- Los bucles de rango evalúan ambos límites `usize` una sola vez de izquierda a derecha.
- Escribe `for { ... }` para un bucle incondicional.
- La iteración sobre colecciones requiere un arreglo indexable o una `view` con nombre y copia el elemento.

## 5. `assert`, `defer` y `source_location()`

- **`assert(cond)`**: detiene la ejecución (trap) inmediatamente si `cond` es falso.
- **`defer call(...)`**: programa una llamada interna sin valor de retorno (con argumentos escalares evaluados al registrarse) para ejecutarse justo antes de salir del bloque actual, antes de `drop` implícitos o reinicios de `region`.
- **`source_location()`**: intrínseco integrado sin argumentos que devuelve `"path:line:col@offset"` como `view str`.

---

- Anterior: [Variables, tipos y operadores](../basics/)
- Siguiente: [Estructuras, enums y switch](../structs-enums-and-errors/)
