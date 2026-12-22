# Browser movement, 1,000 independent XY updates

Ubuntu amd64, i5-12450H, headless Chrome 159, Emscripten 3.1.69.
[Verification harness](../../../examples/batch/verify.mjs) and
[Wasm digests](SHA256SUMS). The v2 Wasm matches the
[3.40 baseline](../frames-v2-340/run-1.json). Run both sides again
in Chrome. The earlier Node timings are not a control for Chrome.

Median across three new browser processes of each process's p95,
in microseconds per 1,000-row update. Compare within each pair only.
The host was not isolated. CPU frequency, JIT and scheduling varied.

| Function | Layout | v2 | v3 |
| --- | --- | ---: | ---: |
| checked_row | AoS | 7.0 | 6.5 |
| checked_row | SoA | 4.9 | 4.7 |
| move_row | AoS | 5.4 | 4.9 |
| move_row | SoA | 4.9 | 4.9 |

Each sample averages 1,000 synchronous updates using performance.now().
Alternate pair order, warm up 20 samples per side, retain 40, take the
38th sorted observation. Inputs alternate signed XY changes and their
inverse. The harness checks the resulting positions after an extra forward
step. Both sides include validated JS calls and copies to reusable output.
V2 keeps positions internally, receives 8 bytes per row and returns 16.
V3 receives 16 bytes including positions and returns 12 including status.
Packing, rendering and Worker messaging are outside timing. checked_row
uses checked addition like v2. move_row additionally checks widened sums.
These measurements support parity for this workload only. Retain v1
for shared X shifts and v2 for existing sprite consumers.

Samples in nanoseconds per update are in [run 1](run-1.json),
[run 2](run-2.json) and [run 3](run-3.json).
