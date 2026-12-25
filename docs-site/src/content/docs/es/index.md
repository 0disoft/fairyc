---
title: Fairy C
description: Un lenguaje experimental de programación de sistemas nativo con limpieza explícita de recursos, verificación de préstamos e interoperabilidad con C.
---

Fairy C es un lenguaje experimental de programación de sistemas diseñado para compilar binarios nativos pequeños como C, detectando fugas de recursos, préstamos colgantes y desbordamientos de enteros en tiempo de compilación.

El compilador actual `fairyc` (`v4.38.0`) es un prototipo Stage 0 escrito en Go. Compila paquetes `.fy` mediante un backend C11 (o un backend nativo LLVM en destinos Linux seleccionados, además de un destino experimental de biblioteca `wasm32-unknown-emscripten` para navegador) usando la cadena de herramientas C del sistema (MSVC + Windows SDK en Windows, o GCC/Clang en Linux). Las nuevas plantillas de consola usan por defecto **`fairyc-language/23` (SDK `2.2.0`)**, y `--template v4` habilita de forma opcional los contratos de ejecución de **`fairyc-language/24`**.

**v4.38.0 cubre únicamente el compilador y el servidor LSP.** La verificación independiente por un operador está incompleta y la revisión de transición de Brownie sigue en espera.

> **Advertencia**: No se recomienda usar Fairy C en proyectos críticos antes de `v7.7.0`. Cuando se publique `v7.0.0`, todas las versiones anteriores y sus dependencias descendentes serán eliminadas.

## Por dónde empezar

- **Primeros pasos**: [Introducción](./start/introduction/) · [Instalación y configuración](./start/installation/) · [Primer programa](./start/first-program/)
- **Aprender el lenguaje**: [Variables, tipos y operadores](./language/basics/) · [Funciones y flujo de control](./language/control-flow-and-functions/) · [Estructuras, enums y switch](./language/structs-enums-and-errors/) · [Arreglos, slices y vistas](./language/arrays-and-slices/) · [Propiedad, préstamos y recursos](./language/memory-and-resources/) · [Módulos, paquetes y std](./language/modules-and-projects/)
- **Ejemplos**: [Interoperabilidad con C y aplicaciones Win32](./examples/c-interop-and-win32/)
- **CLI y estado**: [Uso de la CLI y errores comunes](./cli/commands-and-errors/) · [Soporte actual y limitaciones](./support/status-and-limits/)

## Fairy C frente a Brownie C

Mientras **Fairy C** compila ejecutables nativos independientes y bibliotecas C/OS, **Brownie C** es un lenguaje incrustado independiente para reglas y comprobaciones de bytes dentro de una máquina virtual acotada. El propio compilador y la VM de Brownie C están escritos en Fairy C.
