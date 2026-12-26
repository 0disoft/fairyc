---
title: Introducción
description: Por qué existe Fairy C, qué ideas usa en lenguaje 23 (y lenguaje 24 opcional) y en qué se diferencia de Brownie C.
---

Programar en C da control directo sobre la memoria y las API del sistema operativo, pero es fácil olvidar un `free()`, tocar datos ya liberados o dejar que un entero se desborde en silencio.

Fairy C es un lenguaje experimental de programación de sistemas que mantiene ejecución nativa cercana a C sin recolector de basura, dejando que el compilador detecte errores de propiedad, préstamos y aritmética antes de ejecutar.

## Ideas clave del lenguaje (lenguaje 23 / 24 opcional)

- **Los recursos saben cómo limpiarse**: los tipos que mantienen handles o búferes se declaran como `resource` con un bloque `drop { ... }`. Al salir del ámbito, el compilador programa la limpieza automáticamente.
- **Movimiento frente a préstamo (`view` y `edit`)**: transfiere la propiedad explícitamente con `move`, o presta acceso de solo lectura (`view T`) / mutable exclusivo (`edit T`) mientras el compilador comprueba conflictos.
- **Aritmética entera verificada**: el desbordamiento entero y la división por cero detienen la ejecución (trap) en lugar de envolver en silencio.
- **Errores explícitos y etiquetas `@effects(...)`**: las funciones que pueden fallar declaran `-> T fails E` y usan `try`/`catch`. Las funciones que interactúan con consola, sistema de archivos, reloj o red declaran `@effects(...)`. El lenguaje 24 opcional (`--template v4`) añade contratos `[execution]` y límites de costo `alloc`, `wait`, `device` y `submit`, inspeccionables con `fairyc effects --json`.
- **Interoperabilidad directa con C**: las estructuras `@repr(C)` y las declaraciones `extern C` (con contratos explícitos de propiedad para punteros) permiten llamar directamente a bibliotecas C y API de Win32.

## Dónde encaja hoy

Fairy C funciona bien para utilidades CLI nativas pequeñas, envoltorios de ABI de C y aplicaciones Win32 concretas.

Como el compilador es un **prototipo Stage 0 (`v4.43.0`)**, utiliza los comandos estables (`new`, `check`, `lock`, `prepare`, `effects`, `build`, `run`, `test`, `bind`, `ffi-check`, `build-lib`, `migrate`, `explain`, `doctor`, `targets`) y trata `fairyc experimental ...` como herramientas internas de desarrollo. La conformidad formal de destinos (`fairyc targets` muestra `supported: no`) y una biblioteca estándar completa siguen en progreso.

## ¿En qué se diferencia de C++ y Rust?

- **Frente a C++**: Fairy C elimina cabeceras `#include`, macros de preprocesador, excepciones, herencia de clases y sobrecarga de operadores. Usa importaciones `use` por ruta, manejo de errores `fails`/`try`/`catch`, bloques `resource drop`, verificación de préstamos `view`/`edit` en compilación y aritmética/límites verificados.
- **Frente a Rust**: Fairy C busca una superficie más pequeña y cercana a C compilada a través de una cadena de herramientas C11 del sistema (más un backend LLVM en destinos Linux seleccionados). Stage 0 actual no tiene traits, macros, `async` ni anotaciones explícitas de vida `'a`; separa `struct` copiables simples de `resource` de propiedad única con `drop { ... }`, y rastrea capacidades de E/S con `@effects(...)`.
- **Madurez**: a diferencia de C++ y Rust, que cuentan con ecosistemas maduros de producción, Fairy C sigue siendo un **prototipo experimental Stage 0**.

## Fairy C frente a Brownie C

| Aspecto | Fairy C (`.fy`) | Brownie C (`.brc`) |
| --- | --- | --- |
| Propósito | Programas nativos y bibliotecas independientes | Reglas y comprobaciones de bytes incrustadas en un host |
| Ejecución | Compilado vía C11 o backend LLVM en Linux seleccionado | Ejecutado en una VM de bytecode acotada |
| Acceso a OS y C | `extern C` directo y E/S de stdlib | Sin llamadas arbitrarias a C, archivos ni red |
| Presupuesto | Ejecución nativa normal del OS | Acotado por un presupuesto de instrucciones `--fuel` |
