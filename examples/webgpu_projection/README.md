# 2.5D projection on WebGPU

The [Fairy kernel](src/main.fy) rotates (16, 8) by a quarter turn in 1,000
steps, translates by (28, 28), subtracts 5 pixels of elevation and rounds
each coordinate to the nearest pixel, breaking ties away from zero. The
result is an 8 × 8 sprite at (20, 39). A 16-byte signed integer record feeds
the [existing renderer](../webgpu_move_x/renderer.mjs) and its WGSL shader.
The original integer fixture remains a separate test.

## Rebuild and run

Use a clean checkout, the repository Go toolchain, Emscripten 3.1.69,
Node.js (tested with 26.15.1), unzip and a WebGPU-capable browser. From
the repository root on Ubuntu, with emcc and node on PATH, run

```sh
go build -o /tmp/fairyc-projection ./cmd/fairyc
cd examples/webgpu_projection
FAIRYC=/tmp/fairyc-projection sh build.sh
node serve.mjs
```

Open http://127.0.0.1:8080/ and check for a pass. Stop the server with
Ctrl+C. The build requires a fresh output path. Keep a previous build
directory intact for rollback and serve its matching loader, module,
verification code, renderer and shader together.

[build.sh](build.sh) invokes the experimental scalar linker with
`--release --f32-bits`. [measure.mjs](measure.mjs) checks all four hashes
against build.json, inspects the module, then runs the CPU checks in Node.
[verify.mjs](verify.mjs) repeats them in the browser and reads back the GPU
record and all 4,096 RGBA pixels. A missing adapter fails the browser run.

## Numeric checks

The only foreign calls are sinf, cosf, sqrtf and atan2f from the Emscripten
C library. Angles are radians. The scalar boundary carries binary32 words.
The sample compares sine and cosine at each angle to JavaScript Math, and
distance and bearing for (±3, ±4) in all four quadrants. Absolute tolerance
is 0.000002 for these inputs. Distance uses sqrt(x² + y²) for these bounded
coordinates and can overflow for large inputs. The projected positions
allow half a pixel plus 0.00001 for floating error. Exact half ties, adjacent
values below half magnitude and the final rectangle have exact checks.

## Local release measurement

Ubuntu x86-64, Chrome 159.0.8154.112 headless with Vulkan WebGPU on Intel
Gen-12LP. Two builds in fresh project directories produced the same Wasm
SHA-256, `9055785515c0bc6730b6a8ec749eb32bba22f8f5c53627b26f664692bddd1c86`.

| Metric | Result |
| --- | --- |
| Wasm only, raw / gzip level 9 | 7,669 / 5,193 bytes |
| Imports | 0 |
| Public exports | fairy_sin, fairy_cos, fairy_distance, fairy_bearing, fairy_x, fairy_y |
| Runtime exports | memory, _initialize, __indirect_function_table, _emscripten_stack_restore, emscripten_stack_get_current |
| Linear memory before / after | 16,777,216 / 16,777,216 bytes |
| Reserved stack / pointer before / after | 1,048,576 / 1,052,512 / 1,052,512 bytes |
| CPU projection including JS calls and staging | 0.5 ms |
| Upload and command submission | 16.9 ms |
| Remaining queue wait | 120.1 ms |
| Uploads / logical bytes / draws | 1,000 / 16,000 / 1,000 |
| Final GPU result | (20, 39, 8, 8), 64 white pixels, 4,032 black |

Times are medians of five page loads, each processing 1,000 steps. The CPU
pass stages all positions before the upload loop. The submission interval
includes writeBuffer, encoding, canvas copies and queue submission. Queue
wait measures the remaining wall time until onSubmittedWorkDone resolves.
It excludes validation readback and cannot isolate GPU execution time.
The stack snapshots measure balance only. Peak stack use and other devices
remain unmeasured. These measurements do not define a speed threshold.
