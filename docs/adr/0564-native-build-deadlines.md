# ADR 0564 – Native build deadlines and failure diagnostics

- Accepted on 2026-12-11

The Go CLI accepts `--compile-timeout-seconds` and `--link-timeout-seconds`
on `build`, `run` and `package`. Each takes an integer from 1 through 600.
These values control native tools. They leave the program execution timeout,
language and SDK choices, lock format and success report schemas unchanged.

Without flags, preserve the current deadlines. Linux partitioned builds share
60 seconds with linking, Linux single-unit builds retain their per-tool
deadline, and Windows limits each compiler, resource compiler and linker
invocation to 60 seconds. Commands where the compiler driver performs both
steps report the phase as compile/link. With either flag, Linux has a compile
phase budget and a separate link budget. Windows applies the corresponding
budget per invocation. An omitted value in either case uses 60 seconds.
The explicit Linux single-unit path compiles the runtime and links in separate
tool invocations. Eligible optimized system GCC builds can reuse the generated
unit object. Preprocessing and cache recovery use the original compile phase
budget. A link retry shares the deadline that started with the first link.

Caller cancellation and Ctrl+C propagate to the current native build.
Compiler and link failures identify the stage and, when available, the
generated unit or declared project source. Linux starts standalone tools in
their own process groups and Windows places each tool in an owned job before
it runs. A timed-out or canceled link does not invalidate a cache hit or
trigger recovery. Status 6 and stderr report failures and cancellation. The
existing atomic publication boundary retains the previous image until
replacement begins.
