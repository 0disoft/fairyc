# 1080p mixed scene rehearsal

This opt-in workload fixes the local reference device to Intel ADL GT2
(PCI 0x46a3 on card1, Chrome gen-12lp). Use Ubuntu amd64, headless
Chrome with hardware Vulkan, Node with Playwright, Emscripten 3.1.69,
unzip and GCC. From this directory set FAIRYC to an absolute compiler
path. The measurement is specific to this device and browser. It does
not qualify a GPU class or a physical display.

```sh
work=$(mktemp -d)
./build.sh "$work/site"
./check.sh "$work/site"
node run.cjs "$work/site" "$work/pilot" pilot
node report.mjs "$work/pilot"
node run.cjs "$work/site" "$work/full" full
node report.mjs "$work/full" >"$work/report.json"
```

The server uses loopback and serves only the fixed scene assets. Each
run snapshots their hashes before opening the browser. Keep plan.json
and the numbered samples together. The pilot records 240 frames after
60 warmups. Full starts five fresh Chrome processes sequentially. Each
records 10,000 frames after 60 warmups. Allow about 14 minutes at 60 Hz.
Do not run other GPU tests concurrently. No external downloads or paid
services are part of the runner.

## Work per frame

* [move_row](../batch/src/main.fy) updates 10,000 2D sprites. A 100 by
  100 grid moves in bounded, deterministic steps.
* The four-lane SoA [transform](../engine_math/src/main.fy) transforms
  another 10,000 points. The host puts an axis-aligned box around each
  transformed center in the orthographic view. [cull3](../batch/src/main.fy)
  tests all six planes. Touching the boundary counts as visible. Check
  each result against a JavaScript predicate, then compact the visible
  set into 2D markers. This exercises 3D visibility, without a mesh or
  depth-buffer workload.
* The Fairy source array limit is smaller than this scene. The host
  uses the emitted FGP2 target and bindings and expands the instance
  range on the CPU. Each frame has a new revision. The persistent
  [renderer](../webgpu_submit/renderer.mjs) validates it and submits
  one instanced draw to an RGBA8 WebGPU canvas without pixel readback.
  It waits for completion before the next revision. No parallel frame
  policy is activated.

## Interpreting evidence

Each sample stores CPU preparation ms, host writeBuffer ms, GPU pass ms
or null, animation callback interval ms and visible 3D count. Preparation
includes Wasm copies, CPU checks and packet validation. Upload measures
the host calls only. GPU timing uses a pair of render-pass timestamps
when the adapter offers timestamp-query. The optional renderer call
`scene.submit(owner, false, {profile:true})` returns uploadMs and gpuMs
on completion. The query buffer is mapped after submission. Query
resolution and synchronization affect cadence. The intervals do not
sum to end-to-end latency.

The interval uses performance.now at successive requestAnimationFrame
callbacks in a cross-origin isolated page. It includes browser pacing
and scheduling. It is a proxy, not a scanout timestamp. A 59.96 Hz
refresh period is already about 16.68 ms. Keep the original 16.67 ms
budget and publish the fraction strictly above it. Normalize subtraction
noise to nanoseconds, then use nearest-rank percentiles. Every process
must have at most 1% over budget. A pilot never grants a pass.

A stale ticket, wrong serial, failed visibility check, hidden page,
WebGPU error or unreleased tracked resource aborts the run. Publication
counts include warmups. Resource counts refer to explicitly destroyable
buffers, textures and query sets created by the application. They exclude
browser-owned canvas textures and driver memory. The report also requires
zero pending tickets after detach and equal visible counts across trials.
These are local regression checks. No report changes a shipping default.

## Local reference run

Ubuntu amd64, i5-12450H, Intel ADL GT2, Chrome 159.0.8154.112 with
Vulkan, Emscripten 3.1.69. Values are p99 milliseconds except the
last column, which counts callback intervals strictly above 16.67 ms.
The raw run used plan SHA-256
`d601348712be84e867d1b5b5eedbda47ed0a8ef82765b2e56995fa709007e51c`
over compact JSON. All three compute passes ran for every frame.

| Process | CPU | Upload | GPU | Callback | Over budget |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 | 2.250 | 0.545 | 0.968 | 17.04 | 48.17% |
| 2 | 2.235 | 0.540 | 0.964 | 17.04 | 48.01% |
| 3 | 2.255 | 0.545 | 0.966 | 17.04 | 48.63% |
| 4 | 2.230 | 0.540 | 0.978 | 17.03 | 48.35% |
| 5 | 2.225 | 0.545 | 0.964 | 17.05 | 48.60% |
| Pooled | 2.240 | 0.540 | 0.968 | 17.04 | 48.352% |

24,176 of 50,000 measured intervals exceeded the target. The cadence
gate failed. All five trials agreed on the visible count at every frame
(131 to 138 markers). Each published 10,060 valid submissions including
warmup. Reusing larger vertex allocations left seven tracked resources
created per trial, zero new allocations of these types after warmup,
zero still live after detach and zero outstanding submissions.
