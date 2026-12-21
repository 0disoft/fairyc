# Fairy C 2.88 development surface

See [verified kernels and native tools](0029-verified-kernels.md) for the 2.30–2.88 development features.

The Go frontend accepts the [language 22 grammar](../../spec/grammar/language-22.ebnf).
The Go CLI defaults to language 22 for console projects. Use `--template v1`
for language 21. The standalone candidate still requires language 21.
See [SDK selection and examples](0021-language-sdk.md). Use `[0 repeat 4096]`
to initialize a fixed array with a repeated value.

See [generic hardware programming](0018-generic-hardware.md) for cross-module dimensions, floating vectors and local atomic storage.
See [scoped jobs](0019-parallel.md) for split borrows and joined results.
See [hardware parallelism](0013-hardware.md) for vectors, CPU dispatch and atomic operations.

See [native generation](0014-native.md) for LLVM builds, code inspection and RV64 assembly.

## Try the compiler

Run with an Ubuntu AMD64 development build of the Go CLI.

```sh
fairyc new hello --uid example.hello
cd hello
fairyc prepare --all
fairyc check --locked
fairyc fmt --check --workspace
fairyc test --native --locked
fairyc run --locked
```

The [example](../../examples/name_first/src/main.fy) exercises both branches
of a fallible call, resource transfer and borrowed array iteration.
Its [tests](../../examples/name_first/tests/main.fy) import the root by its path.

## Contract

- Use `language = "fairyc-language/22"` in each local package manifest.
  The source root determines module paths. Production and test files in a package
  must agree on their generation. The lock language and workspace cache inputs
  distinguish the generations. Public interface serialization and runtime ABI
  are shared for equivalent declarations.
- A complete statement ends at a newline, a closing brace or EOF. A line may
  continue after a binary operator. Semicolons and explicit module declarations
  are rejected. Imports precede declarations. The last segment is the default
  alias. The compiler reserves mem, mmio, cpu, simd and atomic as import aliases.
- Declare immutable locals with `x := value` or `x: T = value`. Use `var`
  for mutable storage. A local cannot shadow a visible local. Untyped module
  constants currently default to i32. Omitting a function result means void. The root main.fy entry main() supplies exit status zero for fallthrough and bare returns.
- A half-open range captures both usize bounds once in left-to-right order.
  Collection loops currently require a named indexable array or view and copy
  the indexed element. `for condition` and `for` lower to ordinary loops.
- `view T` and `edit T` are checked borrows. Use `from parameter` to
  specify a returned borrow's source. Write `move name` for a consuming use
  of a named resource. Only resources can declare a `drop` block. Its receiver
  is `self`. Pointer types are `*T` and `*const T`. Raw access and assembly
  retain their existing unsafe, target and native execution requirements.
- In a function returning `T fails E`, `return value` and `fail error`
  construct the corresponding Result variants. Prefix `try` propagates an error.
  A binding initializer can handle it with `catch err { return err }` when
  that return is valid in the enclosing function. The operation evaluates once.
- Existing semantic admission still applies. The preview does not cover all
  Stage 0 features, especially state declarations, closures,
  and some FFI forms. See [compile-time programming](0012-compile-time.md) for generic aggregates. See [memory and FFI](0011-memory-and-rv64.md) for
  inline foreign ownership and layout contracts.

## Migration

```sh
fairyc migrate --from 1 --to 2 --check
fairyc migrate --from 1 --to 2 --check --json
fairyc migrate --from 1 --to 2 --write
fairyc prepare --all
fairyc test --native --locked
```

The check returns 1 when edits are ready. It makes no workspace changes.
The converter accepts language 21 projects and local dependencies under
the workspace root using src/ and optional tests/. It handles simple
generic declarations and calls, direct call propagation in statements and
bindings, ascending unit-step usize loops with literal bounds, byte
iteration over a named input, and simple identifier transfers identified
by the compiler. Unsupported forms require manual conversion. It compares
parsed structures, verified signatures, effects, foreign contracts and
cleanup paths and lists tests before publishing. It does not run the program.
The write command saves originals in `.fairyc-v1-backup/` and regenerates
the source lock. Keep this directory until the converted project is verified.
To roll back, preserve later edits separately, restore the backup contents to
the package root and remove the generated fairy.lock if the backup has none.
A pre-existing backup blocks another write.
