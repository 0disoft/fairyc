# ADR 0582 – FFI contracts and C declaration checks

The 1.6 Go CLI keeps language 21, SDK 2.0.0, public interface v6, runtime
and lock encodings. `internal/hir/ownership.go` owns the typed slot model,
validation, consumption and acquisition rules, success conditions and
conversion to the existing comma-separated wire representation. Semantic
analysis, resource flow and C helper generation use these rules.
`ownership-diff` continues to compare the canonical public representation.

## Check a header

`fairyc ffi-check <module> --header <header>` verifies the workspace, selects
a root package module, and checks all its foreign declarations, including
private and scalar-only declarations. Use a self-contained C11 header
for the adapter used by Fairy. For example, in `examples/sqlite_resource` run

```sh
fairyc ffi-check sqlite --header native/sqlite_adapter.h
```

Linux AMD64 GCC checks a temporary translation unit using `-fsyntax-only`,
strict prototypes and C11 generic selection against the address of each
link symbol. The top-level header must be a regular file at most 4 MiB.
Relative paths resolve from the workspace. Nested quoted includes use the
original header directory. Run only on trusted headers and build inputs.
No executable or workspace lock is written.

The probe uses the backend's target scalar and raw pointer mappings.
Missing symbols, macros, incompatible signatures, pointer depth or pointee
qualification fail the check. C-compatible typedefs are accepted.
Unchecked pointer contracts, callbacks and record transports are outside
the initial subset. The probe does not load a library or check link exports,
ownership promises, pointer lifetimes or runtime behavior. Use
`ffi-wrap --check` for byte-level drift in generated helpers and
`ownership-diff` to review public contract changes.

The [SQLite](../../examples/sqlite_resource/README.md) and
[zlib](../../examples/zlib_resource/README.md) adapters include their own
headers. Native tests exercise the cleanup obligations separately.
