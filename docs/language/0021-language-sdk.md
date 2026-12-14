# Fairy C 2.11 development SDK

The Go console template uses language 22 and SDK 2.2.0. The SDK ships
name-first sources for io, process, num, bytes, text, alloc and fs.
Imports select the optional allocator, vec and json modules. Existing
language 22 locks can still select 2.0.0 or 2.1.0. Language 21 defaults
to 2.0.0. Keep the old lock for reproducible builds. To adopt the new SDK
on language 22, run `fairyc lock`, review fairy.lock and run
`fairyc prepare --all` before native builds.

## Offline reference

Run these commands from any directory on Ubuntu AMD64 with the development CLI.

```sh
fairyc language --json
fairyc examples --list
fairyc examples --topic ownership
fairyc new hello --uid example.hello
cd hello
fairyc examples --topic io > src/main.fy
fairyc lock
fairyc check --locked
fairyc run
```

Replace only the newly generated main file. The examples are standalone
programs and the generated template tests are specific to the original main.
The [grammar](../../spec/grammar/language-22.ebnf) describes the syntax
extensions. The [language guide](0010-name-first.md) covers semantic limits.
Backend support varies. For example, the io example uses byte buffer C
symbols outside the RV64 C11 subset.

## Ownership in generic code

A parameter declared directly as a by-value type parameter T may use
`move` at an ownership transfer. When T specializes to a copyable scalar
the operand is copied. Resource specializations require an explicit move
and retain normal lifetime checks. Compare `fairyc examples --topic vector`
and `fairyc examples --topic vector-ownership`.

## Migration

Use the [migration procedure](0010-name-first.md#migration) at the workspace
root. The converter stages local sources, manifests and tests in a temporary
directory and compares verified function signatures, effects, foreign
contracts and cleanup paths. It checks test discovery before writing.
Review the diff and run the actual tests before removing the backup.
