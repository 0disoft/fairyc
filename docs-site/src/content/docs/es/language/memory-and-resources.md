---
title: Propiedad, préstamos y recursos
description: Comprende Copy vs move, préstamos view/edit, bloques drop de resource, arenas region, @effects y punteros unsafe en Fairy C lenguaje 23.
---

Este capítulo cubre las ideas centrales de Fairy C: evitar el uso después de liberar y los olvidos de limpieza en tiempo de compilación, permitiendo al mismo tiempo bajar a `unsafe` y punteros de C cuando hablas con el sistema operativo.

## 1. Copy frente a `move`

Los valores pequeños e inertes (`i32`, `bool`, los `struct` simples) se copian automáticamente al asignarse o pasarse a una función.

Los valores declarados como `resource`, en cambio, representan propiedad única (como un archivo abierto o un búfer asignado). En sintaxis name-first (lenguaje 22+), pasa un recurso con nombre usando `move nombre` de forma explícita; volver a usar la variable original después se rechaza con `E1101`.

## 2. Préstamos con `view` y `edit`

Para permitir que otra función lea o modifique datos sin ceder la propiedad, préstalos:

- **`view T` (préstamo compartido)**: pueden coexistir múltiples lectores.
- **`edit T` (préstamo exclusivo)**: solo puede haber un prestatario mutable activo a la vez.

```fairyc
read_num(n: view i32) -> i32 {
    return *n
}

add_ten(n: edit i32) {
    *n += 10
}

main() -> i32 {
    var score: i32 = 67
    add_ten(edit score)
    return read_num(view score)   // 77
}
```

Lee o actualiza un préstamo escalar mediante `*n`. Las funciones que devuelven una referencia prestada deben declarar `from parametro` para vincularla a su origen; devolver una referencia a una variable local se rechaza.

## 3. Limpieza automática: `resource` y `drop`

En lugar de emparejar manualmente cada `CreateFile` o `malloc` en cada `return` anticipado, añade un bloque `drop { ... }` a un `resource` (su receptor es `self`):

```fairyc
resource Buffer {
    data: *u8

    drop {
        // Se ejecuta automáticamente al salir del ámbito, break, continue o return
    }
}
```

- Los campos de un recurso permanecen privados fuera de su módulo.
- Si la limpieza produce un efecto, declara `@effects(...)` en el recurso; quienes lo posean también deberán declararlos (`E7102`).
- Los recursos hijos dependientes pueden declarar `@depends_on(a, b)` para cerrarse siempre antes que sus propietarios.

## 4. `region`: ámbitos de arena en bloque

Cuando asignas muchos búferes temporales que comparten el mismo tiempo de vida, usa un bloque `region`:

```fairyc
use std.alloc

use_scratch(arena: alloc.Arena) -> i32 {
    var mutable_arena := move arena
    region scratch in edit mutable_arena {
        // Las asignaciones temporales dentro de scratch se reinician juntas al salir del bloque
    }
    return 0
}
```

## 5. `@effects(...)`: autoridad externa explícita

Las funciones que tocan E/S externa o recursos del host declaran `@effects(...)`:

```fairyc
@effects(console)
greet() {
    // Permite llamar a funciones de consola
}
```

Nombres comunes son `console`, `filesystem`, `environment`, `process`, `network`, `clock` y `random`. Todo llamador que invoque una función `@effects(...)` —o libere un recurso cuyo `drop` requiera efectos— debe incluir esos mismos efectos (`E7102`). El lenguaje 24 opcional (`--template v4`) añade cuatro límites de costo (`alloc`, `wait`, `device`, `submit`) y perfiles `[execution]` (`frame.update`, `frame.submit`, `kernel.irq`), verificados con `fairyc effects --json --trace` (`E7103`).

## 6. `unsafe` y punteros sin procesar (`*T` / `*const T`)

Al llamar a funciones Win32 o C (`extern C`), usa `*T`, `*const T` y una función `unsafe` o un bloque `unsafe { ... }`:

```fairyc
extern C c_free(p: consume *void)
```

- Las declaraciones `extern C` en lenguaje 22+ anotan cada parámetro de puntero sin procesar con un contrato de propiedad (`borrow`, `consume`, `retain`, `out owned`) o marcan `@ffi_unchecked`. El lenguaje 23 añade `@ffi_release` para reforzar las fronteras públicas de propiedad C.
- `unsafe` solo habilita conversiones de punteros sin procesar, desreferencias y llamadas externas; **no** omite `@effects(...)`.
- El literal `null` solo puede usarse para inicializar o comparar (`p == null`, `p != null`) punteros sin procesar, nunca préstamos seguros `view T` ni `edit T`.

---

- Anterior: [Arreglos, slices y vistas](../arrays-and-slices/)
- Siguiente: [Módulos, paquetes y std](../modules-and-projects/)
