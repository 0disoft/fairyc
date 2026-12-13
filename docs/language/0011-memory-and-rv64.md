# Fairy C 2.1 memory and RV64 preview

Use the Go compiler with [language 22](0010-name-first.md). The
[example](../../examples/rv64_memory/src/main.fy) shares a fixed pool between
a buffer and a vector. Its scalar register test uses ordinary local storage.

## Inspect a record

Run from the example package.

```sh
fairyc layout Header
fairyc layout NativeHeader --json
fairyc layout Counter --target riscv64-linux-gnu
```

The command checks workspace MIR and uses the same aggregate resolver as C
emission. The default layout target is x86_64-linux-gnu. A name must identify
one struct. The [JSON contract](../../spec/cli/layout-v1.schema.json) uses
byte units and reports the effective alignment of each field.

| Declaration | Size | Alignment | Last field offset |
|---|---:|---:|---:|
| @packed Header | 6 | 1 | 2 |
| @layout(C) NativeHeader | 8 | 4 | 4 |
| @align(64) Counter | 64 | 64 | 0 |

- `@layout(C)` uses the existing repr(C) field and ABI checks.
- `@align(N)` requests a minimum alignment. N must be a decimal power of
  two from 1 through 4096. Size includes the resulting tail padding.
- `@packed` places fixed-width integer and floating scalar fields consecutively.
  Read or copy a field before taking a reference. Borrowing a potentially
  unaligned field is rejected. Packing does not change byte order.
- Explicit packing and alignment require nonempty structs, are mutually
  exclusive and cannot be combined with C ABI layout. The initial emission
  path is Linux C11 using GCC or Clang attributes and static assertions.
- Public layout changes affect interface hashes. MIR containing explicit
  layouts or additional scalar immediates uses fairyc-mir-layout/1.
  Language 22 accepts contextually typed i8, i16, u16, u64 and isize integer
  literals and finite f32/f64 floating literals. Floating values retain their
  destination precision through binary MIR and hexadecimal C literals.
  This extends storage and transfer. The checked arithmetic set is unchanged.

## Ownership at the C boundary

```text
extern C {
    prepare(db: borrow *void, output: out owned **void on success) -> i32 success 0 effects(filesystem)
    finish(handle: consume *void on success) -> i32 success 0
    open() -> owned *void
}
```

Parameter modes are `borrow`, `retain`, `consume` and `out owned`. Pointer
returns accept `owned` or `borrow`. Only consumption and output acquisition may
use `on success`. A conditional signature requires an i32 result and explicit
`success 0`. Omit the condition if even a failed call can produce an owned
handle. Declarations lower to the language 21 ownership slots, including
their existing adoption and cleanup checks. Calls still require unsafe.

The mem namespace accepts zero, set, copy_raw, move, compare, read_unaligned,
write_unaligned, volatile_read, volatile_write, compiler_barrier and byte_swap.
Typed operations use the existing specialization syntax such as
`mem.volatile_read@[u32](address)`. Raw operations retain their unsafe scope
checks. The safe slice operations mem.copy and mem.fill are unchanged.

## Linux RV64GC LP64D

The Ubuntu cross build needs riscv64-linux-gnu-gcc and target glibc static
libraries. Tests additionally need qemu-riscv64 on PATH. Run only trusted
programs and tests. QEMU user mode does not isolate a guest from host files.

```sh
fairyc experimental target-spec riscv64-linux-gnu
fairyc build --target riscv64-linux-gnu --release
qemu-riscv64 build/riscv64-linux-gnu/rv64-memory
fairyc test --target riscv64-linux-gnu --runner qemu --release
```

The cross compiler uses -march=rv64gc -mabi=lp64d -static. A generated C
guard and an ELF64 machine, entry and float ABI check precede publication.
The binary has a target-specific output directory. Tests use individual
temporary images, time limits and nonzero status reporting. This preview
does not offer native locks, guest I/O flags, parallel jobs or JSON test
output. Hardware execution, full foreign ABI classification, the full SDK,
RVV, RISC-V inline assembly and bare metal remain unqualified.
