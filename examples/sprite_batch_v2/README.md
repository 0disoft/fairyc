# sprite_batch_v2

Fairy C 3.40 candidate, language 23. Compare independent
deltas with absolute positions from an external rule engine. The
[fixture](fixture.json) and example run without Brownie C.

From this directory, check the source and inspect the plan without a
browser SDK:

```sh
fairyc check --target wasm32-unknown-emscripten
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --frame-buffer-v2 --export main::move_axis=fairy_step --release --plan
```

To link and verify with Emscripten 3.1.69, Node and unzip, use fresh paths:

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --frame-buffer-v2 --export main::move_axis=fairy_step --release --output build/batch.zip
unzip build/batch.zip -d build/batch
node verify.mjs build/batch
node verify-memory.mjs build/batch
```

In the browser, serve the extracted files together. Initialize once:

```js
import {load} from "./build/batch/fairyc.mjs";
import {applyCells} from "./positions.mjs";

const session = await load();
const initial = session.init(Int32Array.of(10,20,8,8, 30,10,6,6));
const scratch = new Int32Array(4);
const moved = session.tickBatch(Int32Array.of(-3,0, 4,1), initial);
const frame = session.applyPositions(Int32Array.of(7,20, 34,11), moved);
console.log(frame.copyTo(new Int32Array(8)));

function publishCompletedTick(cells, expected) {
    return applyCells(session, cells, scratch, expected);
}
```

Use one update path per tick. The two calls above demonstrate that
reapplying the resulting coordinates leaves positions unchanged.
Capture the expected frame before starting an external calculation.
Only pass a complete, successful result. A stale handle returns false.

For Brownie ABI 5, supply one signed LE i64 cell per coordinate in
x0,y0,x1,y1 order. The adapter checks i32 range before submission.
Keep the reusable scratch array separate from the input and discard
its contents on failure. For two sprites the external result takes
32 bytes, the packed positions take 16 bytes and the output frame
takes 32 bytes including width and height. Close the session with
`session.shutdown()` when done. This probe checks CPU bytes only.

## Recovering a frame

With the 3.34 loader, retrieve a fresh handle after a trap. A replacement
instance may reuse generation 1. Discard pending work from the old epoch.

```js
function update(session, deltas, expected) {
    try {
        const frame = session.tickBatch(deltas, expected);
        return {applied: !!frame, frame: frame || session.frame()};
    } catch (error) {
        if (!(error instanceof WebAssembly.RuntimeError)) throw error;
        return {applied: false, frame: session.frame(), error};
    }
}
```

Render the returned frame, report any trap and wait for new input.
A failed recovery closes the session and propagates both errors.
The Node probe requires 3.34 and checks repeated recovery after an
absolute update as well as invalidation of old handles.

## Memory and session lifetime

The 3.35 [memory probe](verify-memory.mjs) exercises both update modes
through growth to the 32 MiB ceiling, trap recovery and shutdown.
Grow only when the host needs additional pages. Record capacity stays fixed.

```js
const handle = session.frame();
const before = session.stats();
if (before.pages < before.maxPages) session.grow(1);
const copy = handle.copyTo(new Int32Array(handle.bytes / 4));
```

Growth preserves the current handle. A successful update replaces it.
Recovery also replaces the instance and resets the page count. Keep the
copy if it must survive an update or shutdown. See the
[Frames v2 memory contract](../../docs/abi/wasm32-emscripten.md#frames-v2-memory-and-lifetime-in-335).

## Checked bindings and cache

With Fairy C 3.36, run these commands in this example directory.
The first extraction keeps an independent record from the trusted build.
Keep it outside the deployment. Use a fresh output path for each build.

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --frame-buffer-v2 --export main::move_axis=fairy_step --release --bindings --cache \
  --output build/bound.zip
unzip -p build/bound.zip bindings.json >build/trusted.json
unzip build/bound.zip -d build/bound
node ../../tools/verify-browser.mjs build/trusted.json build/bound
node verify-bindings.mjs build/bound
tsc --strict --noEmit --target es2022 --module nodenext consumer.mts
```

The Node probe checks the real module, changed signatures and a changed
digest. The final command checks [the TypeScript consumer](consumer.mts).
For browser use, serve the verified files together and call
`loadChecked()` with Web Crypto available. For a warm build, change only
the output path to `build/warm.zip`. A hit reports `compile_link=0` and
`node_verify=1`. An unsupported SDK may bypass the cache.

## Hardware WebGPU check

First complete [Checked bindings and cache](#checked-bindings-and-cache).
Keep the independent record from the original build. Run the CPU and
hardware checks separately. The latter uses Playwright, Chrome and a
physical WebGPU adapter. On Linux with Vulkan, from this directory:

```sh
node verify.mjs build/bound
WEB_CHROME=1 WEB_VULKAN=1 node check-gpu.mjs build/trusted.json build/bound
```

The [runner](check-gpu.mjs) verifies the original directory and a temporary
copy before serving the example on loopback. It uses the existing
[renderer](../webgpu_move_x/renderer.mjs) and [shader](../webgpu_move_x/sprite.wgsl).
The host supplies signed LE i64 result cells for the absolute update.
No Brownie engine, GPU runtime or browser is bundled.

The [probe](verify-gpu.mjs) compares the two uploaded records against
`frameHexLE` and reads all 4,096 RGBA pixels of the 64 × 64 attachment
at each checkpoint. The two rectangles cover 100 white pixels. Points
(8,21) and (35,12) are white and (6,21) is black.

| Checkpoint | Cumulative uploads | Cumulative draws |
| --- | ---: | ---: |
| Independent deltas | 1 | 1 |
| Absolute coordinates after resetting CPU positions | 2 | 2 |
| Second sprite overflow, before redraw | 2 | 2 |
| Restored frame in the new epoch | 3 | 3 |

Each accepted submission uploads 32 bytes. The overflow check uses
34 + INT32_MAX to keep both sprites visible in the last valid frame.
The failed tick must leave the GPU attachment and buffers unchanged.
Readbacks are for verification only. Exit 0 means hardware verification
passed. Exit 2 with `not-run` means missing prerequisites or no accepted
hardware adapter. A validation failure exits nonzero.

## Frame input discovery

From this directory, run these read-only commands without Emscripten.
The first also works outside a workspace.

```sh
fairyc capabilities --frame-contract --json
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc --frame-buffer-v2 --export main::move_axis=fairy_step --bindings --plan --frame-contract
```

Read `profiles["frames-v2"]` from discovery or `frameContract` from the
checked plan. The original plan is under `build`. Each record has four
little-endian i32 fields. For N records, each update needs 8 × N bytes
in an Int32Array. Select `tickBatch` for deltas and `applyPositions` for
absolute coordinates. Keep the returned handle for this session only.
See the [contract](../../docs/abi/wasm32-emscripten.md#frame-input-discovery-in-338).

## Automated browser builds

Use Fairy C 3.39 or later for JSON diagnostics. Run the following from
this directory. Stop on a nonzero exit and parse stderr as a single
`fairyc.browser-diagnostic/v1` object for the build-lib commands.

| Stage | Prerequisites | Result |
| --- | --- | --- |
| Check and plan | Fairy C alone | Checked source and a JSON plan on stdout |
| Link | Emscripten 3.1.69 and Node | Verified archive at a fresh output path |
| CPU | Node and unzip | Checked bindings and sprite bytes |
| GPU | Playwright, browser and hardware WebGPU | Separate [pixel check](#hardware-webgpu-check) |

```sh
fairyc check --target wasm32-unknown-emscripten
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc --frame-buffer-v2 --export main::move_axis=fairy_step --bindings --release --plan --frame-contract --diagnostics-json
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc --frame-buffer-v2 --export main::move_axis=fairy_step --bindings --release --diagnostics-json --output build/auto.zip
unzip build/auto.zip -d build/auto
node verify-bindings.mjs build/auto
node verify.mjs build/auto
```

For `FRAME_EXPORT`, preserve the function on the left of the equals sign
and correct the symbol to `fairy_step`. For `FRAME_SIGNATURE`, compare the
actual and expected parameter and return types before changing source.
For `PROFILE_CONFLICT`, select only the intended profile. Request a new
plan after correcting the input. See [failure reports](../../docs/abi/wasm32-emscripten.md#browser-diagnostics-in-339).

## Candidate comparisons

From this example directory, use Bash, a trusted Fairy C v3.40.0
candidate on PATH, Emscripten 3.1.69, Node with Web Crypto and unzip.
Start with a fresh build/compare directory. Keep the trusted records
outside each served site. For a cold run set XDG_CACHE_HOME to an empty
temporary directory. Keep Playwright's installed browser path explicit
if overriding its cache location.

```sh
set -eu
mkdir -p build/compare
for mode in scalar frames batch; do
  flags=()
  case "$mode" in
    frames) flags=(--frame-buffer) ;;
    batch) flags=(--frame-buffer-v2) ;;
  esac
  for i in 0 1 2 3; do
    fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
      --export main::move_axis=fairy_step --release --bindings "${flags[@]}" \
      --cache --output "build/compare/$mode-$i.zip"
    cmp "build/compare/$mode-0.zip" "build/compare/$mode-$i.zip"
  done
  unzip -p "build/compare/$mode-0.zip" bindings.json >"build/compare/$mode.json"
  unzip -q "build/compare/$mode-0.zip" -d "build/compare/$mode"
  node ../../tools/verify-browser.mjs "build/compare/$mode.json" "build/compare/$mode"
done
node verify.mjs build/compare/batch
node verify-memory.mjs build/compare/batch
node verify-bindings.mjs build/compare/batch
node ../webgpu_move_x/verify-batch.mjs build/compare/batch
for i in 1 2 3; do
  node benchmark.mjs build/compare >"build/compare/run-$i.json"
done
```

With Playwright, Chrome and Playwright Firefox installed, run the
Worker probe separately from the hardware check. Both require verified
bindings. A missing GPU cannot qualify as a pixel pass.

```sh
WEB_CHROME=1 node check-worker.mjs build/compare/batch.json build/compare/batch
WEB_CHROME=1 WEB_VULKAN=1 node check-gpu.mjs build/compare/batch.json build/compare/batch
```

See the [timings and limits](../../docs/benchmarks/frames-v2-340/README.md)
and the [optional Brownie engine comparison](../../docs/ops/v3.40.0-brownie-handoff.md).
