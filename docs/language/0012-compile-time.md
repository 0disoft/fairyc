# Compile-time programming in Fairy C 2.2

Use `fairyc-language/22` in the manifest. The [example](../../examples/compile_time)
combines fixed storage, static assertions, a generic resource and target selection.
In a copy of that directory run `fairyc prepare --all`, `fairyc check --locked`,
`fairyc test --locked` and `fairyc test --native --locked`. With the RV64 cross
toolchain and QEMU installed, run `fairyc test --target riscv64-linux-gnu --runner qemu`.

## Static evaluation

```fy
const square(n: usize) -> usize {
    return n * n
}
const COUNT: usize = square(2)
static_assert(COUNT == 4)
```

A const function returns one pure scalar expression. The evaluator checks
arithmetic, rejects cycles and limits evaluation depth and work. A regular
call can still execute at runtime. Constants default to i32. Specify usize
for dimensions and layout results. A resolved local module constant can
supply the length in a local binding such as `data: [COUNT]i32 = [1, 2, 3, 4]`.

The intrinsic calls `size_of(Header)` and `align_of(Header)` give byte counts.
`offset_of(Header, size)` takes a field name and gives a byte offset.
`field_count(Header)` counts declared fields. These calls fold to usize
using the selected target layout. Use supported scalars for size and
alignment or local nonempty flat structs with scalar, pointer or supported
fixed scalar array fields for all four queries.

## Specialization and storage

Type-only declarations such as `resource Box[T]` use the existing generic
checker. Write `Box[i32] { value: 42 }` for construction and `id@[i32](42)`
for a specialized call. Ownership and drop rules apply to the concrete resource.

A language 22 declaration can mix type and value parameters as in
`struct Buffer[T, const N: usize] { data: [N]T }`. Supply a [static dimension](0018-generic-hardware.md) with a value from 1 through 4096 in `Buffer[i32, 3]` or `last@[3](view b.data)`.
Value templates expand on use before semantic checking. Unused bodies receive
syntax checks only. An exported template can also be used from a sibling module in the same package.
At most 256 distinct value and column specializations per file are allowed.
The compiler reserves the fyv2_ prefix for these generated declarations.

For a plain same-file struct Point with scalar fields x and y, [2]Point stores
two records. `SoA[Point, 2]` stores separate inline arrays x and y. Initialize
each column explicitly. This form accepts the same six scalar types and
requires an unannotated, non-generic struct. It performs no implicit conversion.

## Target selection

Inside a function, `when target.arch == riscv64 { return 64 } else { return 42 }`
selects statements before name resolution. Both arms must parse and satisfy
syntax expansion rules. The selected statements enter the surrounding scope.
The else arm is optional.

| Predicate | Accepted values |
| --- | --- |
| target.arch == | x86_64, aarch64, riscv64 |
| target.os == | linux, windows, darwin |
| target.env == | gnu, msvc, apple |
| target.has(...) | sse2 on x86_64, neon on aarch64, rv64gc on riscv64 |

Feature predicates describe target baselines only. Optional extensions and
runtime CPU probing are outside this surface.
