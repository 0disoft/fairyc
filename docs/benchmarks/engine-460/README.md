# Engine SoA batch measurements

Ubuntu amd64, Core i5-12450H, GCC 15.2.0, Emscripten 3.1.69,
Node 26.15.1. [Harness](../../../examples/engine_math/verify.sh),
[input identities](SHA256SUMS), [raw samples](samples.json) and
[gate report](report.json). The native hashes cover emitted C and the
Wasm hashes cover linked modules. Raw rows contain count, scalar ns and
SIMD candidate ns per call. Timing includes checked entry, publication
and copying to a reused destination. Wasm includes the JS binding.
Neither path includes input generation, rendering or Worker transfers.

Each trial alternates measurement order, drops 20 warmups and retains
50 samples per side. One sample averages 500 calls for N=1000 or
100000 native / 10000 Wasm calls for N=1. Take the 48th sorted sample,
then the median across three fresh processes. Compare to the same
verified kernel, SoA layout and checked scalar API. A target must improve
both 1000-row p95 values by at least 15% and regress neither single-row
p95 by more than 5%. Negative improvement denotes a slowdown.

| Target | Kernel | N | Scalar ns | Candidate ns | Improvement |
| --- | --- | ---: | ---: | ---: | ---: |
| Linux x64 | integrate | 1 | 62.159 | 26.067 | 58.1% |
| Linux x64 | integrate | 1000 | 63541.270 | 15937.086 | 74.9% |
| Linux x64 | transform | 1 | 35.887 | 23.005 | 35.9% |
| Linux x64 | transform | 1000 | 24517.238 | 5565.666 | 77.3% |
| Wasm | integrate | 1 | 444.263 | 487.405 | -9.7% |
| Wasm | integrate | 1000 | 16960.886 | 8226.612 | 51.5% |
| Wasm | transform | 1 | 319.933 | 322.278 | -0.7% |
| Wasm | transform | 1000 | 14537.856 | 3868.666 | 73.4% |

Linux x64 passed. Wasm remains opt-in because single particle submission
missed the gate. The candidate uses scalar code with constant offsets
for a single row. Host load was uncontrolled and varied between trials.
These observations do not establish browser, Windows or GPU performance.
