# Caller-owned scratch memory

Fairy C 4.1 adds [std.scratch](../../internal/sdkstdlib/namefirst/optional/std/scratch.fy)
to the indexed name-first SDK. It borrows an existing contiguous array or
mutable byte slice. The module uses no allocator, foreign function, global
cursor or resource destructor. Importing it selects its source in the SDK
lock. Existing Arena and allocator types retain their layouts and policies.

Use this for temporary bytes with a common reuse point, such as CPU frame
updates and early initialization. The caller owns the entire lifetime of
the storage. The [example](../../examples/fixed_scratch/src/main.fy)
checks both a frame and a restricted integer entry.

| Call | Contract |
| --- | --- |
| `scratch.reset(data: edit []u8) -> bool` | Start or rewind. Requires at least size_of(usize) bytes. Returns false without writing if shorter. |
| `scratch.used(data: view []u8) -> usize` | Offset of the next unused byte, including header and padding. Zero for a short buffer or an out-of-range cursor. |
| `scratch.reserve(data: edit []u8, size: usize, alignment: usize) -> edit []u8` | Return an exclusive borrow of exactly size bytes or an empty slice on failure. |

## Storage and validity

Call reset before first use. Keep the same slice base and extent until
the next reset. The first native usize is reserved for a cursor in native
byte order. It may be unaligned. The cursor is internal data, not a wire
format. A plausible in-range number cannot prove prior initialization.
Do not modify the header, change the backing slice or use other aliases
to make concurrent reservations.

The size must be positive and the alignment a nonzero power of two.
Alignment applies to the actual address, including the caller's slice
offset. The computation masks the address and cursor before adding them,
then checks padding and size against the remaining capacity by subtraction.
An invalid request, invalid cursor or insufficient space leaves all bytes
unchanged. The caller must check the returned length before indexing.
Reset only rewinds the cursor. Payload and padding are neither cleared
nor automatically initialized by this API.

The returned borrow originates from data. End its last use before
reserving again, resetting the same storage or moving its owner.
A live shared view also prevents reset. Disjoint jobs should receive
separate backing slices. Only bytes are stored. Keep resources that
need drop in their own lexical scopes. Never encode a live resource
as bytes to bypass cleanup.

## Backend scope

The native C host and LLVM paths are exercised on Linux AMD64. The
freestanding probes check RV64 and x86-64 ELF objects. On freestanding
targets a zero-initialized byte array in a stack slot uses the private
fill loop so LLVM cannot introduce a libc memset for that initializer.
The named external symbol check remains enabled. This module does not
grant browser memory operations or establish interrupt or boot support.
See the [execution contract](0031-execution-contracts.md) and
[reproduction commands](../../examples/fixed_scratch/README.md).
