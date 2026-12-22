# 0614. Endian reads and call-scoped workspace

Status: experimental, Fairy C 4.27 development builds.

## Numeric reads

Extend [the safe byte operations](0600-unaligned-memory-and-endian-reads.md).
Use the following names under `bytes` with either the suffix `_le` or
`_be`. For example, `bytes.read_i16_be(input, offset)` sign-extends
after decoding the two bytes. No import is required. Where std.bytes is
available its import alias works as well. No new SDK module is selected.

| Operation before suffix | Success | Failure |
| --- | --- | --- |
| read_u16 | zero-extended u32 | u32 reason |
| read_u32 | u32 | requested usize offset, unchanged |
| read_u64 | u64 | u32 reason |
| read_i16, read_i32, read_i64 | sign-extended i64 | u32 reason |

Use a byte view and a usize offset. Mutable byte slices also admit a
temporary read. No alignment or padding is required. A reason of 1 means
the offset exceeds the view length. A reason of 2 means a valid offset
has fewer than the requested bytes remaining, including offset equal to
length. The caller can use the same distinction with legacy u32 errors
by comparing the returned offset to the length. No cursor is advanced.
The consumer decides how to map errors, retain fragments or retry.

The [signature table](../../internal/hir/endian.go) defines widths,
signedness and result types. All backends verify the offset before
using the remaining length. They avoid forming offset plus width.
The interpreter and C assemble unsigned bytes before sign extension.
LLVM uses alignment-one loads on supported little-endian targets and
swaps before extension. Numeric reads never carry 64-bit values through
usize. The Wasm scalar library admits direct checked read temporaries
and private read-only byte inputs. Its exports still use the existing
scalar ABI. The [fixture](../../examples/endian_reads/src/main.fy)
uses a fixed buffer for the exported offset probe. Its zero fallback
is local to that probe.

## Borrowing

The [workspace example](../../examples/borrowed_workspace/src/main.fy)
uses a borrowed input and separate output storage for one cell, a site,
a length, presence and a stack slot. It models lifetimes and capacity,
not the Brownie binary representation. Every destination must fit
before the first write. An output with zero capacity leaves the pending
cell available for a later call. Fragments are copied into a caller-owned
buffer. No caller input address survives a call.

Distinct owners already allow these simultaneous borrows. Keep exclusive
borrows and the [scratch reset rules](../language/0032-fixed-scratch.md).
A reset invalidates outstanding reservations and cannot occur while a
borrow will still be used. It only rewinds the cursor. It does not erase
the payload. No new operation for splitting mutable storage is introduced.
