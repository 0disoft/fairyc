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
sdk=$(realpath ../browniec/build/sdk5)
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

The web build uses language 21 and SDK 2.0.0 only for this pinned source.
It drops the unused Linux vec import and omits the unreachable LP64
upper-bound test in a private copy of std::num.i64_from_usize. All wasm32
usize values fit i64. Semantic checks and MIR verification still run.
The standard browser CLI keeps its language 23 admission policy.

## Browser

Serve only fairyc.mjs, fairyc.wasm and verify.mjs from the output directory
on localhost with JavaScript and Wasm MIME types. From the site root run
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
unoptimized code exceeded the JS engine's Wasm local count limit. No
public batch API is provided.
