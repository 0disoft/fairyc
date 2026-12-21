# Brownie move_x engine for wasm32

This integration compiles Brownie rule **source at runtime**. One Wasm
instance contains the Fairy implementation of the compiler, verifier,
Fuel analysis, register allocation and VM. The reviewed C host manages
private plan slots. No external bytecode or user-provided C runtime is
accepted. This prototype is scoped to the move_x_v1 contract.

## Build and compare

Use Ubuntu x86-64, Go, Emscripten 3.1.69, Node.js and an existing Brownie
ABI 5 Linux SDK build from Brownie C commit
`714e275e34ef5f4ca08988a09b0e5843d84c6736`. The SDK build stages an
`engine` source directory beside `sdk`. Run from the Fairy C root with a
fresh output path. The Brownie checkout stays read-only.

```sh
sdk=$(realpath ../browniec/build/sdk5) # must point to a reviewed build
sh examples/brownie_engine/build.sh "$sdk/../engine" /tmp/brownie-web
sh examples/brownie_engine/compare.sh "$sdk" /tmp/brownie-web
```

The build invokes the [Go adapter](../../tools/dev/fairyc-brownie/main.go)
then emcc. It runs the Node checks automatically. The comparison command
builds the SDK's own move_x_v1.c against libbrownie.so.5, reads the same
.brc file into Wasm and compares both complete events. The expected
Linux library SHA-256 is
`c61ada6a36f6d12cbd4c8bba1ea16b3b438c8f1c9ed9963cef72e150db7b0e1f`.
Verify the source snapshot before rebuilding with
`(cd "$sdk/../engine" && LC_ALL=C sh -c 'sha256sum fairy.toml src/*.fy' | sha256sum)`.
Its digest must be
`3a1b80856915f5641a492492c843483a49a17237b4184ccfae420fffcf056f33`.
An upstream source change requires reviewing the adapter and pin together.

The three reviewed snapshots use language 21 and SDK 2.0.0. The adapter
keeps the staged source bytes intact and excludes the unused Linux
`std::vec` pin from the private import graph. Its browser SDK includes
`std::bytes`, `std::text` and the embedded ILP32 `std::num`. The build
records the target-specific SDK identity from `sdk.instance` in
`build.json` as `compiledSDK`. The engine digest still covers the original
manifest and source files. Semantic checks and MIR verification still run.
The standard browser CLI keeps its language 23 admission policy.

## Browser

Run `node serve.mjs` from the output directory to serve the complete test page
on localhost. From the site root run
`await (await import("./verify.mjs")).verify()` in a browser console.
For application code use the matching loader and module as a pair.

```js
import {load} from "./fairyc.mjs";
const engine = await load();
const plan = engine.prepare("rule move_x(x: i32, dx: i32): i32 {\n    return x + dx\n}\n", 5);
if (plan.status === 0) console.log(engine.tick(plan.generation, 10, -3));
```

The source is bounded to 65,536 UTF-8 bytes. Preparation checks the exact
name, two i32 fields and i32 result, freezes the verified program, proves
the upper bound for 16 input bytes and checks it against the requested
Fuel (1 to 16,000,000). Only successful approval changes the active slot
and generation. Status codes 1, 2, 3 and 4 indicate invalid ABI or arguments,
limits, compilation failure and denied approval. A rejected tick throws.
On a rule error the caller retains the original x. Treat a Wasm trap as
terminal and discard the instance. Deploy or roll back complete bundles.

| Fixture | x after tick | Error | Byte offset | Fuel |
| --- | ---: | ---: | ---: | ---: |
| 10, −3 | 7 | 0 | 0 | 5 |
| 2147483647, 1 | 2147483647 | 6 | 49 | 4 |

The offset depends on the exact source bytes. Checks also cover a rejected
4-Fuel replacement, malformed source, wrong rule name, subtraction, stale
generations, independent instances and 64-bit cell transport.

## Worker isolation in 3.17

The adapter also accepts Brownie C commit
`fd5db62970df9b07f3557620d925572b6d90884d` (line-bound returns),
engine digest `38975a95985b379b489edbe7e68e4c362192150d861417d70e348af1a00e93e8`.
Its Linux SDK library SHA-256 is
`2d66e46ee0edb8a32bf06e7461690dd1792498a56befafb0774a2b5dab28ac9a`.
Use the matching SDK for each comparison. The build record identifies
the actual source digest, compiler arguments, exports and file hashes.

Run `node serve.mjs` inside the built site and open http://127.0.0.1:8080/
in a browser. The local server only serves the test page, JS modules, build
record and Wasm. For deployment keep fairyc.mjs, fairyc.wasm, client.mjs
and worker.mjs together on the same origin. Roll back all four together.

```js
import {EngineWorker} from "./client.mjs";
const engine = new EngineWorker();
try {
    const limits = await engine.start();
    const plan = await engine.prepare(trustedSource, 5);
    if (plan.status !== 0) throw Error("preparation rejected");
    const result = await engine.tick(plan, 10, -3, {timeoutMs: 1000});
    if (result.outcome === "return") console.log(result.x, limits);
} finally {
    engine.close();
}
```

- Each client has one dedicated module Worker and one in-flight request.
  Calls while busy reject. Only the current, original plan object is valid.
  A different Worker can have the same numeric generation.
- Pass `{timeoutMs, signal}` to start, prepare, tick, roundtrip or recover.
  Deadlines accept 1–60,000 ms. Defaults are 1,000 ms for tick and 5,000 ms
  otherwise. A pre-aborted signal prevents dispatch. After dispatch, an
  abort or `cancel()` terminates the Worker with AbortError. Timeouts reject
  with TimeoutError. Late replies cannot commit. Browser scheduling can
  delay termination while the parent event loop is blocked.
- A Worker fault or Wasm runtime trap terminates the session. A Brownie
  rule trap is a normal event with the original x. A rejected preparation
  leaves the current plan active. Only the application commits state.
- After a timeout, cancellation or fault, call `await engine.recover()` to
  create a fresh instance and reapprove the last successfully accepted
  source and Fuel. Use the returned plan. No tick is replayed. With no
  approved source, call start and prepare. `reset()` discards approval and
  allows a fresh start. `close()` is terminal.

## Resource limits

Set FAIRYC_WASM_MEMORY and FAIRYC_WASM_STACK in bytes at build time.
Both must be positive multiples of 65,536 up to 2 GiB. Memory must fit
the stack plus static storage. Insufficient space fails the link or smoke
test. Defaults remain 16 MiB and 4 MiB.

```sh
FAIRYC_WASM_MEMORY=16777216 FAIRYC_WASM_STACK=1048576 \
  sh examples/brownie_engine/build.sh "$sdk/../engine" /tmp/brownie-web-small
```

The loader checks the fixed, non-shared memory section and rejects imports.
It validates the stack-first layout and initial pointer, sets the Emscripten
stack limits with a 16-byte lower guard, then initializes the engine.
The host does not expose memory to rules. Each Worker has its own budget.
Browser overhead and JS heap usage are outside the Wasm limits.

Chrome 159 passed the Worker checks at 16/4 MiB on the original snapshot
and 16/1 and 8/1 MiB on the line-bound snapshot. These are move_x results,
not measurements of worst-case stack use. The synchronous loader still
has logical work polls only. External termination requires the Worker
client. Use trusted source. The pinned build uses -O1 -fno-inline because
unoptimized code exceeded the JS engine's Wasm local count limit.

## Ordered batches in 3.18

Use `tick` by default. Call `batchInto` explicitly for 1–4,096 independent
rows of one approved plan. Split at a plan change or a dependency on an
earlier result. The caller controls this grouping. The engine runs the VM in
order and checks the remaining budget before every row. It never speculates
past a failed row.

```js
// Reuse these fixed-size buffers across calls. Each row contains x and dx.
const input = new BigInt64Array([10n, -3n, -7n, 2n]);
const output = new Uint32Array(12);
const result = await engine.batchInto(plan, input, output, 10, {timeoutMs: 1000});
if (result.stop === "complete") {
    // Publish only after all other checks for this game tick succeed.
    console.log(output[0] | 0, output[6] | 0); // 7, -5
}
```

A Worker takes the original plan object. The synchronous interface takes
its numeric generation, returns directly and has no deadline options.
The budget is a u32 total in addition to per-row approval. A row starts
only if the budget remaining covers its proven worst case. Execution
charges actual Fuel. To guarantee admission of all rows, reserve
`count * plan.bound` within the u32 budget.

- Inputs are pairs of sign-extended i32 values in little-endian 64-bit cells.
  Output has six u32 words per row: x low, x high, Fuel used, source byte
  offset, error and detail. Rule errors retain the input x. Error 40 is
  guest failure. Other nonzero errors represent traps.
- The result contains `generation`, `completed`, `spent` and `stop`.
  `complete` includes every row. `fuel` and `argument` stop before an
  underfunded or noncanonical row. `rule` includes the failing event.
  Only the completed prefix is overwritten. Use partial output for
  diagnostics and keep game state unchanged on failure.
- Provide separate, ordinary fixed ArrayBuffers. Neither shared nor
  resizable storage is accepted. The caller owns both buffers. Wait for
  completion before reusing them. Worker dispatch transfers an exact
  input copy and returns only the completed words. Aborted, timed out
  and stale requests never publish output. Recovery never retries a batch.
- Each Wasm instance privately reuses 65,536 bytes of input and 98,312
  bytes of output including counters. Views live only inside that fixed
  instance. No raw memory view is returned to the caller or the rule.

## Chrome measurement

Run `node serve.mjs` from the generated site and use the browser console:

```js
const {benchmark} = await import("./benchmark.mjs");
console.table(await benchmark(false)); // direct
console.table(await benchmark(true));  // Worker
```

Ubuntu AMD64, headless Chrome 159.0.8154.112, line-bound engine, 16 MiB
memory and 4 MiB stack. Each path ran four warmup pairs and 36 measured
pairs in alternating order. Values are nearest-rank p95 microseconds
per complete set, based on block averages of 20,000 direct or 1,000
Worker rows. Input construction, preparation and parity checks are
outside timing. Both paths stage results. Worker times include scheduling,
copies and one message exchange per call.

| Rows | Direct ticks | Direct batch | Worker ticks | Worker batch |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 0.170 | 0.235 | 28.1 | 37.6 |
| 100 | 19 | 7.5 | 2,350 | 50 |
| 1,000 | 175 | 70 | 26,400 | 200 |

The 1,000-row improvement exceeds 15% in this run, but sending a single
row through the batch API exceeds the 5% regression limit. Automatic
batching stays off. The large Worker difference includes replacing
1,000 round trips with one. It does not measure VM arithmetic in isolation.

## Movement dispatch in 3.19

Run this in the generated site's browser console:

```js
const {createMovement} = await import("./movement.mjs");
const game = await createMovement({worker:true});
const positions = new Int32Array([10,20,0]);
try {
    const result = await game.advance(positions, new Int32Array([-3,1,2]),
        new Uint8Array([0,0,3]), 15, {grouped:true});
    console.log(result, positions); // two calls, 15 Fuel, [7,21,19]
} finally { game.close(); }
```

- Each game prepares add and subtract in separate instances with bound 5
  each. The standard build reserves two 16 MiB linear memories, each
  including a 4 MiB stack. Worker mode uses two Workers. Direct mode
  (default) runs synchronously inside the async method.
- Supply 1–4096 positions, equally many i32 deltas and u8 modes in fixed
  ordinary buffers and a u32 Fuel budget. Keep positions separate and
  exclusively owned until the promise settles. Inputs are snapshotted.
  One advance may be active. Modes 0 and 1 add and subtract. Modes 2 and
  3 do the same using the previous staged output and cannot start a tick.
- Grouping is opt-in. Only consecutive independent rows of the same plan
  with in-range results and enough Fuel for the entire run use a batch.
  Singletons, dependent rows, potential overflows and underfunded runs
  use scalar calls. The range check only selects dispatch. The Brownie VM
  computes the published values and diagnostics.
- `completed` counts executed rows including a trapping row. `index`
  identifies that row (zero based). `spent` records actual Fuel and
  `calls` counts VM dispatches. Only `stop === "complete"` commits the
  staged positions. Fuel exhaustion, traps and rejected calls publish
  nothing. Worker `timeoutMs` applies per dispatch. A signal can cancel
  between dispatches or terminate an active Worker. Direct calls cannot
  be interrupted mid-execution. After a Worker exception, close and
  recreate the game for future ticks. Never replay the failed tick.
- This is a consumer of the pinned ABI 5 example. It does not load
  external bytecode or modify the Brownie SDK or its game loop.

### Movement measurements

```js
const {benchmarkMovement} = await import("./benchmark.mjs");
console.table(await benchmarkMovement());
console.table(await benchmarkMovement(true));
```

Use the line-bound snapshot and standard build described above. Each
run uses four warmup pairs and 36 measured pairs per case in alternating
order with the block sizes from the raw benchmark. Times include input
snapshots, dispatch, staging and publication. Initialization and position
parity checks are outside timing. The alternating workload switches
between addition and subtraction every row. Each path must make one
call per row in that workload, including the single-row case.

Ubuntu AMD64, headless Chrome 159.0.8154.112. Median of three run-level
p95 values per column in microseconds per tick (block averages).

| Plans | Rows | Direct sequential | Direct grouped | Worker sequential | Worker grouped |
| --- | ---: | ---: | ---: | ---: | ---: |
| Add | 1 | 0.845 | 0.865 | 48.8 | 49.5 |
| Add | 100 | 14 | 11 | 4,920 | 120 |
| Add | 1,000 | 235 | 125 | 53,400 | 600 |
| Alternating | 100 | 22.5 | 23.5 | 4,450 | 4,990 |
| Alternating | 1,000 | 260 | 275 | 36,500 | 35,100 |

The 1,000-row add case improved by 46.8% direct and 98.9% with Workers,
including the reduction from 1,000 Worker round trips to one. Single-row
Worker p95 varied from 48.8 to 70.4, 26.9 to 38.9 and 53.8 to 49.5
(sequential to grouped in each run). Two runs exceeded the 5% regression
limit despite identical scalar dispatch. Alternating plans showed no
consistent benefit. Keep grouping opt-in pending more stable evidence.

## Reviewed static archives in 3.22

In addition to the two 3.27 snapshots, the adapter accepts the staged
Brownie 3.30.0 engine from `97d9b4e8c3647146bd2618b3342b2cc41db61b2e`.

- Engine SHA-256 `8cccdf55bd562df7d41eabcc0d9bd8b06e8986cdb30af1c13c1e550fec1b5ed1`
- Reference Linux libbrownie.so.5 SHA-256 `fb2550c3db4ff35827561e8082dad4d11b9b429fe982fa34174a18d9800f1581`

Use a matching Linux SDK and staged engine from that revision. A newer
`build/sdk5` symlink can point at an unreviewed engine. Set `sdk` to the
absolute path of the reviewed SDK directory before running these commands
from the Fairy C root. Each output directory must be new.

```sh
sh examples/brownie_engine/build.sh "$sdk/../engine" /tmp/bc-web-source source
sh examples/brownie_engine/build.sh "$sdk/../engine" /tmp/bc-web-static archive
sh examples/brownie_engine/compare.sh "$sdk" /tmp/bc-web-static
node --test examples/brownie_engine/tests/archive.test.mjs
```

Omitting the final argument selects `source`. In `archive` mode, the
Emscripten 3.1.69 tools `emcc`, `emar` and `emnm` must be on PATH. The
builder compiles the three reviewed translation units, creates
`libbrownie_move.a` with deterministic member metadata and checks the
ordered member list and all externally defined symbols before linking.
The archive is a wasm32 link input. Use the matching link flags and
loader. It cannot be linked into a Linux executable. To switch back,
rebuild in a fresh directory with `source` and use its matching site files.

The [review list](../../tools/dev/fairyc-brownie/profile.go) is compiled
into the Go adapter. The adapter hashes the original manifest and staged
Fairy sources and checks the reachable C signatures before emitting
`engine-profile.json`. This generated record includes eight private roots
and their C aliases, the actual C imports with ownership and type data,
input hashes, required tools and link settings. It is an internal build
output. The supported entry point accepts no external profile, digest,
archive or custom linker flags. Keep the build directory private.

`build.json` records the mode, actual compile, archive and link arguments,
stack and memory limits, module interface and SHA-256 values including
the profile and, in archive mode, the archive itself. The browser only
needs the linked module and matching JS files. Source and archive modes
may produce different Wasm bytes. Compare their runtime results.

The comparison checks both complete SDK events and eight signed 64-bit
cell round trips, including values outside the exact JS Number range.
By default it compiles the generated cell runtime with the native C
compiler. Set `BC5_CELL_CODEC` to the absolute path of the trusted
matching Brownie `tools/abi5/cell_codec.h` to compare against Brownie's
own native codec. This input is used only by the Linux comparison.

## Whole-tick deadlines in 3.28

```js
const {createMovement} = await import("./movement.mjs");
const game = await createMovement({worker:true});
const positions = new Int32Array([10,20,0]);
try {
    const result = await game.advance(positions, new Int32Array([-3,1,2]),
        new Uint8Array([0,0,3]), 15,
        {grouped:true, timeoutMs:20, tickTimeoutMs:30});
    if (result.stop === "complete") console.log(positions);
} finally {
    game.close();
}
```

- Optional `tickTimeoutMs` accepts an integer from 1 through 60,000.
  The clock starts inside `advance` before input validation and snapshots.
  Preparation and Worker startup are outside the tick. Omit the option
  to keep the original per-request behavior.
- Each Worker dispatch uses the earlier of the absolute tick deadline and
  its own `timeoutMs` deadline. For example, after 18 ms in the example
  above, the second request has at most 12 ms left. The host rejects
  late replies even if a timer was delayed by a busy event loop.
- A deadline rejects with `TimeoutError`. Cancellation also discards
  staged changes. An in-flight Worker is terminated on timeout or abort.
  Close and recreate the game for future ticks after a Worker exception.
  No failed tick is retried. Direct execution checks before and after
  synchronous Wasm calls and immediately before publication. It cannot
  interrupt a running call or guarantee a hard real-time return.
- Grouping still requires `grouped:true`. Single rows and alternating
  plans use scalar calls. The raw batch API retains its prefix semantics.
  Deploy the matching client and movement modules together with the site.

### Deadline-enabled measurements

Run `benchmarkMovement(false)` and `benchmarkMovement(true)` from the
generated site as in the 3.19 example. Both paths use a 60,000 ms tick
limit. Each case alternates four warm-up pairs and 36 measured pairs.
The table shows the median of three run-level p95 block averages in
microseconds per tick on Ubuntu AMD64, Chrome 159.0.8154.112 headless,
Brownie 3.30.0 source build with 16 MiB memory and 4 MiB stack per instance.

| Scenario | Rows | Direct sequential | Direct grouped | Worker sequential | Worker grouped |
| --- | ---: | ---: | ---: | ---: | ---: |
| same | 1 | 4.290 | 4.525 | 104.200 | 119.100 |
| failure | 1 | 2.985 | 2.840 | 115.000 | 98.300 |
| same | 100 | 128.000 | 31.500 | 6590.000 | 170.000 |
| alternating | 100 | 120.500 | 114.500 | 11980.000 | 11130.000 |
| dependent | 100 | 107.500 | 106.000 | 7490.000 | 6700.000 |
| failure | 100 | 54.000 | 13.000 | 2940.000 | 200.000 |
| same | 1000 | 820.000 | 145.000 | 53800.000 | 500.000 |
| alternating | 1000 | 1090.000 | 1125.000 | 77300.000 | 91600.000 |
| dependent | 1000 | 990.000 | 960.000 | 47400.000 | 46400.000 |
| failure | 1000 | 630.000 | 130.000 | 25500.000 | 700.000 |

The dependent case uses the preceding result after row zero. Alternating
and dependent cases require at least two rows. Failure injects overflow at
zero-based index `floor(count/2)` and checks unchanged positions, error 6,
offset 49 and consumed Fuel. Worker timing includes message round trips.

For 1,000 identical operations, grouped dispatch reduced p95 by
81.9%, 82.3% and 80.9% directly and 99.1%, 99.2% and 98.8% with Workers.
Single-row p95 changed by +5.5%, −5.4% and +14.2% directly and −22.2%,
−20.1% and +24.0% with Workers. Both modes exceeded the 5% single-row
regression limit in at least one run despite identical scalar dispatch.
Keep grouping opt-in. Alternating plans remain sequential.
