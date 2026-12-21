# Native code generation in Fairy C 2.8

The Go compiler can generate LLVM IR directly from the same verified MIR
used for C output. The LLVM preview is opt-in. The default build continues
to use the C backend. Use `fairyc build --backend c` to return to it on
Linux. Unsupported native operations stop the build before publication.

## Try it

In a copy of [native_backend](../../examples/native_backend), use a Linux
x86-64 host with Clang on PATH. Development testing used Clang 21.

```sh
fairyc lock
fairyc build --backend native --locked --release
./build/native-backend
echo $?
fairyc emit --mir
fairyc emit --ir
fairyc emit --asm --release
fairyc inspect src/main.fy --function fib --release
fairyc inspect --allocations
fairyc inspect --vectorization --release
```

The example returns 42. Its loop calls a function taking and returning
two i32 fields in an eight-byte C-layout record. The x86-64 SysV and
RV64 LP64D lowering packs the first field into the low 32 bits of one
integer register. This calling convention is covered by a C caller
test. The generated symbols are private compiler details.

The native subset includes bool, u8, i32, u32, i64, usize, integer
arithmetic with checked branches, direct calls, loops, assertions,
checked shifts, fixed scalar array lists with usize indexing and natural
[integer C records](0015-backend-contract.md), including nested fields and fixed arrays. SIMD supports integer splat, extract, add, sub,
mul, and, or and xor. See [native C calls and memory](0016-native-ffi.md)
for integer pointers and companion C sources. See [native ownership](0022-native-ownership.md) for resources and enums. Use the C backend for
runtime-dependent
SDK operations and other unsupported instructions. All functions in
the input module must lower. Both Linux paths retain trap process
statuses from 129 through 135. The LLVM preview does not emit runtime
source receipts.

See [generic hardware programming](0018-generic-hardware.md) for LLVM CPU dispatch, atomics and floating vectors.

## Compilation and measurements

- `--cpu baseline` selects x86-64 or RV64GC. `--cpu native` requests
  local CPU features on Linux x86-64. A build with a CPU option and no
  explicit backend selects LLVM. Avoid distributing host-tuned binaries.
- `--locked` checks the source lock. It does not pin Clang or the linker.
- `--release` selects -O3. The default is -O0. IR and MIR output describe
  the input to optimization. MIR is compiler-private JSON.
- `inspect` reports JSON for a whole-module compilation. Code sizes are
  ELF object symbol sizes before linking. Stack bytes come from compiler
  stack-usage records, with null for unavailable measurements. IR slots
  are counted before optimization. See [cost measures](0017-incremental-native.md) for external calls.
  Checked branches are counted before optimization. Inline reports list
  successful LLVM inline remarks. Vector instruction names are inferred
  from assembly register use and may include moves. These observations
  do not prove loop vectorization or bounds-check elimination.
- `--cache` on baseline Linux targets compiles separate LLVM modules per
  function. The key covers function IR, referenced signatures, target,
  compilation flags, Clang path and version. Objects are checksummed
  and atomically published under the user's cache directory in
  `fairyc/llvm-v1`. Unchanged functions avoid recompilation. An eligible
  [final cache hit](0017-incremental-native.md) also avoids linking. Separate compilation limits cross-function inlining.
  Omit the option to rebuild as a whole module.

## RISC-V

```sh
fairyc build --backend native --target riscv64-linux-gnu --cpu rv64gc --release
qemu-riscv64 build/riscv64-linux-gnu/native-backend
fairyc build --target riscv64-none-elf --release
```

The Linux cross build uses Clang's RISC-V code generator and
`riscv64-linux-gnu-gcc` as the static link driver. Use baseline-compatible
startup objects and libraries. The [RV64GC guidance](0013-hardware.md)
also applies here. The freestanding experiment produces only
`build/riscv64-none-elf/native-backend.o`, an ELF64 relocatable with
only explicitly declared [board imports](../adr/0607-rv64-board-abi.md) permitted as undefined symbols.
It uses the same LP64D data layout, selects
`target.os == none` and `target.env == elf`, and lowers traps to
`llvm.trap`. A board still requires startup code, a stack and a linker
script. The target is outside the published Linux target inventory.

## Freestanding x86-64

On Linux AMD64, `fairyc build --target x86_64-none-elf` emits a SysV LP64
object without a red zone. The board supplies startup and linking. See the
[link probe](../../examples/x86_64_board/README.md) and [ADR 0608](../adr/0608-x86-64-freestanding.md).

## Checked assembly

Language 22 accepts one through eight consecutive instruction strings
per block. The compiler expands them in order with the same operand
clauses. Each instruction passes separate type, clobber, target and
ownership checks. Instructions need not remain adjacent after lowering.
Use an explicit unsafe block. The LLVM x86-64 subset covers the
[checked register instructions and fences](../adr/0604-inline-assembly.md).
Memory operands remain available on the C path.

```fy
unsafe {
    when target.arch == riscv64 {
        asm riscv64 {
            "sub {result}, {a}, {b}"
            in a
            in b
            out result
        }
    }
}
```

RV64 accepts nop and register add, sub, and, or, xor with same-type
i32, u32, i64 or usize operands. A register update uses
`"add {x}, {x}, {y}"` with `inout x` and `in y`. The backend selects
word add/sub for 32-bit values. No arbitrary strings, fixed-register
clobbers or memory accesses are admitted on this target.
