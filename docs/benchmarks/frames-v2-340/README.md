# Frames v2 on the v3.40.0 candidate

Use v1 for a single shared X delta. Choose v2 for independent XY changes
or completed external positions. This comparison does not change defaults.

## Measurements

Median of three process p95 values, nanoseconds per update. The first
pair uses the same +1 X shift with unchanged Y. The second uses varying
signed deltas on both axes. Compare within a pair only.

| Records | Shared X v1 | Shared X v2 | Independent XY scalar | Independent XY v2 |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 329 | 319 | 279 | 167 |
| 100 | 1592 | 1248 | 39592 | 754 |
| 1000 | 3374 | 4787 | 547743 | 5125 |
| 10000 | 22543 | 35012 | 2356481 | 49129 |
| 65536 | 153271 | 213207 | 23964564 | 374227 |

At 1,000 records the independent update reduced measured p95 by 99.1%
against 2,000 individual checked JS calls (15% target). The scalar
wrapper checks arguments at every call. These results include that cost.
They cannot predict speedup over raw Wasm, native code, Brownie VM ticks,
Worker messages or GPU rendering. The shared X path cost 41.9% more than
v1 at 1,000 records. V2 copies a pair per record and processes both axes.

At one record, shared X improved by 3.0% on the aggregate but
[run 1](run-1.json) regressed from 196 to 224 ns (+14.3%), exceeding
the 5% tolerance. The independent comparison stayed inside tolerance
in all three runs. Keep the opt-in boundary. Treat single-record numbers
as throughput samples, not proof of a latency bound.

## Method

[Compiler and package identities](../../ops/v3.40.0-brownie-handoff.md).
Ubuntu 26.04.1 LTS AMD64, i5-12450H, Node v26.15.1, Emscripten 3.1.69.
All modes use the installed Linux candidate, release optimization,
checked bindings and the same [axis kernel](../../../examples/sprite_batch_v2/src/main.fy).
See the [commands](../../../examples/sprite_batch_v2/README.md#candidate-comparisons).
The benchmark alternates order, drops 20 warmups, records 40 samples per
side, then takes sorted sample 38. One sample averages 1,000 updates at
N=1, 20 at N=100 and one otherwise. Each frame tick includes copyTo into
a reused destination. Scalar updates the destination in place. Inputs
are prepared outside timing. Final arrays must match exactly.
Raw ns samples, Wasm hashes and session stats are in [run 1](run-1.json),
[run 2](run-2.json) and [run 3](run-3.json). Host load was uncontrolled.

With 256 initial 64 KiB pages, active frame storage was 32N bytes for
v1, 40N for v2, with respective reservations 2,097,152 and 2,621,440
bytes. Both rejected 65,537 records. No memory growth was requested.
A separate instrumented 1,000-record tick including copyTo constructed
two Int32Array views in v1 and one in v2, plus one frozen handle each.
This counts explicit JS constructions only. No total heap or GC estimate.
The [crossing probe](../../../examples/webgpu_move_x/verify-batch.mjs)
observed one Wasm call for each delta or absolute update at 1, 1,000
and 65,536 records.

A fresh cache gave three misses. Three repeat builds per profile gave
9/9 hits with compile_link=0, emcc_version=1 and node_verify=1. Each
archive matched its own cold bytes. This does not cover input changes.
