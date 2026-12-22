# Reproducible range frames (experimental)

Use language 24 and a pure [batch row](../batch/README.md). From this directory
with an absolute FAIRYC compiler path, Emscripten, GCC, Chrome and Playwright
available, choose a fresh output directory outside the example.

```sh
export FAIRYC=/absolute/path/to/fairyc
out=$(mktemp -d)/frames
./verify.sh "$out"
# Replace the affinity list with four separate physical cores on your host.
taskset -c 0,2,4,6 ./bench.sh "$out"
```

For an individual bundle run `fairyc lock` then
`fairyc experimental emit-batch --locked --target x86_64-linux-gnu --layout aos --workers 4 --export main::advance`.
The zip ends in `-w4.zip`. Select 1, 2, 4 or 8 at emission time.
Without the option the serial bundle stays the default. The executor
does not accept kernel.irq or nested parallel MIR. No new language syntax,
ECS, shared Wasm memory or external callbacks are required.

The compiler partitions [0,count) at floor(count × i / width). Jobs view
an immutable input snapshot and edit disjoint spans of the inactive
output. The same capture conflict check as structured jobs applies before
emission. Empty spans have no effect. Each worker owns its result until
join. The first failing global row wins regardless of completion order.
Publish once after every slot succeeds. Do I/O, GPU submission and other
side effects only after successful completion. Zero rows preserve the
previous state. A failed frame never replaces that state.

## Linux amd64

Link batch.c as C11 with `-pthread`. One serialized host owns each linked
instance. Open with `fy_batch_open()`, then call
`fy_frame_run(handle, count, input, bytes, output, capacity, cancel, timeout_ms)`.
Use the exact disjoint byte spans from batch.json. Keep input immutable
and output exclusively borrowed until return. The caller participates in
a lazy fixed pool. The single-row path without cancellation or deadline
directly uses the serial API. The optional pointer to an atomic uint32
must stay valid throughout the call. Set it to nonzero to cancel and
leave it set through join. Zero milliseconds disables the monotonic
deadline. Native cancellation is cooperative every 64 rows and before
commit. A nonterminating row can prevent join. Read the last commit with
`fy_batch_read`. Always call `fy_batch_close` to join and release threads.

## Browser

Use target `wasm32-unknown-emscripten`. Build kernel.mjs with the flags
in [verify.sh](verify.sh) and serve the module set together over HTTP
with the Wasm MIME type. Each active slot receives one transferred copy
and runs a separate Wasm instance in a dedicated module Worker. SoA
columns are reindexed at both boundaries. Input must be a private
Uint8Array. Submit only one frame at a time.

```js
import {createFrame} from './frame.mjs';
const frames = createFrame();
try {
  const result = await frames.run(1, new Uint8Array(8), {timeoutMs: 5000});
  if (!result.code) console.log(frames.read());
} finally { frames.close(); }
```

Pass an AbortSignal as `signal` to cancel. Timeout includes worker
startup. A stale response, failed worker, cancellation or timeout retires
the entire pool. Retry only by explicit new submission. Closing aborts
outstanding work and discards the published copy.

Codes 0–5 retain the batch meanings. Stale generation is 1. Row status
and trap (4 and 5) expose row and reason through batch getters or the
returned object. Cancellation, deadline and worker failure are 6, 7
and 8. Invalid JS arguments and overlapping submissions throw.

## Local measurements

Ubuntu, i5-12450H, GCC 15.2 -O3, four physical cores (0,2,4,6).
Each run alternates call order, warms up ten pairs, then takes 100
pairs at 65,536 rows and 50,000 pairs at one row. The table lists
serial / frame nanoseconds per call in three runs, including snapshots
and output copy, excluding setup. The same emitted bundle supplies
both functions. These are host-specific microbenchmarks.

| Case | Run 1 | Run 2 | Run 3 |
| --- | ---: | ---: | ---: |
| Integer advance AoS p50 | 33316129 / 8626878 | 33598911 / 8685703 | 34537117 / 8933876 |
| Integer single p99 | 565 / 567 | 563 / 565 | 572 / 573 |
| [SIMD integrate](../engine_math/src/main.fy) SoA p50 | 513164 / 942539 | 553670 / 1060812 | 596236 / 1092490 |
| SIMD single p99 | 46 / 42 | 49 / 54 | 48 / 52 |

Only the heavy 96-step integer case meets both thresholds (at least
2x throughput and at most 5% single-row p99 regression by median).
Keep the light integration case serial. The timings do not establish
a universal crossover or browser speedup. In Chrome 159 with Emscripten
3.1.69 and on Linux, the 4,099-row integer fingerprint is e5b71fe4 for
both layouts and all four widths. Browser checks randomize real reply
delivery, mutate the caller input after submission, and exercise stale
generations, cancellation, timeout, trap, status and recovery.
