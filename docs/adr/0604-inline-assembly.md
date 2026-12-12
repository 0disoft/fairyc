# ADR 0604 — Checked inline assembly

Accepted for v1.29.0. Native code generation supports x86_64-linux-gnu with
GCC or Clang and the default AT&T assembly dialect. The interpreter cannot
execute this operation. Other native targets reject it at emission.

## Source contract

Each contextual `asm` statement inside an explicit `unsafe` block describes
one instruction. An unsafe function still needs the block. The target and
instruction precede the operand, clobber and memory clauses.

```fairyc
module main;

fn i32 main() {
    var u32 value = 0x12345678;
    unsafe {
        asm {
            target x86_64;
            instruction "bswap {value}";
            inout reg value;
        }
    }
    assert(value == 0x78563412);
    return 0;
}
```

The example reverses the bytes of a 32-bit value. Declare each name once.
Use `in reg src;` for an input, `out reg dst;` for assignment to a mutable
destination and `inout reg dst;` to read and then replace that destination.
At most two inputs and one output are allowed. An inout counts toward both.
Placeholders match the declared names. Register arithmetic uses matching
`i32`, `u32`, `i64` or `usize` operands and machine-width results, including
wraparound. Ordinary Fairy arithmetic keeps its checked semantics.

| Template | Operands | Required effects |
| --- | --- | --- |
| `mov {src}, {dst}` | in src, out dst | none |
| `bswap {dst}`, `not {dst}` | inout dst | none |
| `neg {dst}` | inout dst | `clobber cc;` |
| `add {src}, {dst}` or sub, imul, and, or, xor | in src, inout dst | `clobber cc;` |
| `mov ({p}), {dst}` | in p, out dst | `memory read;` |
| `mov {src}, ({p})` | in src then in p | `memory write;` |
| `pause`, `nop` | none | none |
| `lfence`, `sfence`, `mfence` | none | `memory barrier;` |

A single memory clause defaults to `memory none;`. Non-memory instructions
also accept `memory barrier;` to constrain compiler reordering. Only the
fence templates above emit CPU fences. Each clobber clause names a distinct
member of cc, rax, rcx, rdx, rsi, rdi or r8 through r11. Register allocation
belongs to the C compiler.

Loads and stores also support `u8`. The raw pointer element must match the
value type and stores require a mutable pointer. Existing ownership and loan
checks apply. Known null or insufficient ranges are rejected and generated
code traps on a dynamic null. The caller must ensure live, accessible storage
and synchronization. A memory clobber provides no atomicity.

## Lowering and compatibility

The compiler translates checked forms into fixed volatile GNU assembly with
positional operands and a memory clobber for read, write or barrier effects.
No source text is interpolated. Labels, jumps, calls, stack manipulation,
arbitrary instruction sequences and naked functions are outside this set.

Modules with assembly use `fairyc-mir-asm/1`. Other modules retain their
existing format. SDK and lock contracts are unchanged. To roll back, replace
assembly with equivalent portable operations and regenerate artifacts with
the previous compiler.
