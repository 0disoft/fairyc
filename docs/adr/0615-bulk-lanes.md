# 0615. Fixed-block aggregation for the embedded engine

Experimental in 4.28 development builds on Linux AMD64.

Keep the [integer SIMD](0603-simd-intrinsics.md) operations private to
the implementation. The language 24 example in examples/bulk_lanes
uses a complete borrowed block. No vector crosses a C API. The native
probe uses 64-bit usize for packed results. A biased pair can reach
8589934590, so this example must not be used on a 32-bit target.

| Mode | Value for exactly 16 bytes |
| --- | --- |
| 0 | Unsigned dot product with ones, widened before accumulation |
| 3 | Equality mask with bit zero for byte zero |
| 7 | Population count of the mask |
| 5, 6 | Low and high byte column sums packed in separate 16-bit halves, stride 2 or 4 |
| 9 | Two little-endian i32 fields in stride 8 records, offset 0 through 4, sign bit flipped per field |

The caller checks full blocks and valid field descriptors. Each packed
column fits in 16 bits. The engine applies the endian weights or removes
two sign biases per block. For search, test the mask before counting
trailing zeros and scan the remainder without padding. The pinned VM
owns the 1 MiB limit, malformed record errors, scalar tails, charging
and polling. Irregular records such as stride 3 use the scalar path.

The validation tool resolves the example in the checked compiler unit
and appends a private test bridge. GNU ld redirects selected 16-byte
calls from the frozen engine object. Other modes use the original host.
The harness simulates a scalar-only device and injects stop requests.
AVX2 is only exercised through the existing host feature check. The
reviewed browser engine has scalar lanes only. No Wasm SIMD or public
build-lib support is implied.

Keep the C dispatcher. The candidate did not consistently match its
64 KiB thread CPU cost, particularly on projections. Inspect lane.asm
for compare and mask instructions and the cost of dynamic extraction.
Reconsider each mode only after parity and repeatable performance on
the intended host. The experiment requires no deployed migration.
