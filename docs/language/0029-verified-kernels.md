# Verified kernels and native tools

## 2.30 — Fixed vector contracts

`fairyc capabilities --matrix --operation simd.compress --backend native --target x86_64-linux-gnu`
returns fairyc.capabilities/v3. The fixedSIMD entries list accepted logical
shapes by backend. Empty lists mean unavailable. CPU-specific instructions
still require the corresponding positive runtime guard. Shape support
does not guarantee a particular instruction or an installed toolchain.

## 2.31 — Native array views

LLVM carries indexed borrows as a private pointer and usize length. Array
borrows, subranges, length, empty, indexed reads, element loans and writes
use the existing verified MIR. Subranges require start <= end <= length.
The failure edge still enters the existing cleanup and bounds trap path.
Byte literals use immutable storage. These descriptors are not C ABI types.

## 2.32 — Access summaries

Native lowering propagates scalar borrow read/write summaries across
direct internal calls with a bounded iteration budget. Unknown uses,
raw operations, foreign calls and escaping references stay conservative.
Consecutive successful checks of the same descriptor and index can
share one proof. Use `inspect --optimization-report --release` for
bounds, cost, register data and LLVM optimization remarks together.
