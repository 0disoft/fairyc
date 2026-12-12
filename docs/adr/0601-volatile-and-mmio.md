# ADR 0601 – Volatile access and MMIO

Fairy C v1.26.0 adds native observable integer accesses and a compiler
barrier. All forms require an unsafe block or unsafe function. Ordinary
declarations and an imported `mmio` module retain precedence.

| Expression | Contract |
|---|---|
| `volatile_read<T>(p)` | One volatile read from `ptr T` or `ptr mut T`, returning T. |
| `volatile_write<T>(p, value)` | One volatile write of a T through `ptr mut T`. |
| `mmio::read_u8(p)`, `mmio::read_u32(p)` | Read a register of the specified unsigned width. |
| `mmio::write_u8(p, value)`, `mmio::write_u32(p, value)` | Write a register of the specified unsigned width through a mutable pointer. |
| `compiler_barrier()` | Emit a sequentially consistent compiler signal fence. |

T must be explicitly selected from `u8`, `i32`, `u32`, `i64` and `usize`.
The register forms select T from the name. Both forms use the same checked
MIR operation. The target must provide the expected scalar width, natural
alignment and a native word at least as wide as the access. On current
64-bit targets `usize` occupies eight bytes.

```c
module main;

fn i32 main() {
    var u32 reg = 0;
    unsafe {
        let p = ref mut reg as ptr mut u32;
        volatile_write<u32>(p, 17);
        mmio::write_u32(p, 42);
        compiler_barrier();
        let u32 first = volatile_read<u32>(p);
        let u32 second = mmio::read_u32(p);
        assert(first == 42 && second == 42);
    }
    return 0;
}
```

## Guarantees and limits

The pointer is evaluated once before the write value. Native C uses
a volatile-qualified lvalue of the selected type even when a read result
is discarded. Existing known allocation bounds, live safe loans and
permissions still apply. Known nulls are rejected. Dynamic null and
misaligned addresses abort before access. Device registers must use
their required access width and alignment. The unaligned copies of
[ADR 0600](0600-unaligned-memory-and-endian-reads.md) are unsuitable
for observable register access.

The caller is responsible for obtaining a valid mapping, meeting device
read and write restrictions, and providing any required hardware ordering.
The compiler cannot infer device permissions from a numeric address.
Access uses native byte order. The C11 barrier uses
`atomic_signal_fence(memory_order_seq_cst)`. It supplies no CPU or device
fence. Volatile access provides no atomicity, thread synchronization,
device completion or guarantee of a single hardware bus transaction.

## Compatibility

The C11 native backend is the supported route. The interpreter and
experimental C++23 workspace subset do not implement this register API.
Hardware mappings and bare-metal runtime support remain outside scope.
Programs using these operations require `fairyc-mir-volatile/1`.
Older programs keep their prior artifact version. SDK, language revision,
ABI and lock formats are unchanged. To roll back, remove the new calls
and rebuild from source using v1.25.
