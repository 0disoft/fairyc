# move_x_v1 on WebGPU

The [Fairy C kernel](src/main.fy) computes the next x coordinate with checked
i32 addition. The browser owns the WebGPU device and the two 64 × 64 canvases.
This example uses the [v3.9 frame API](../../docs/abi/wasm32-emscripten.md#frame-buffers-in-39)
without adding GPU calls to the language.

## Build and run

From this folder, with the Fairy C 3.10 Go CLI, Emscripten 3.1.69 and Node.js
on PATH, use a fresh output path.

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --frame-buffer --export main::move_x_v1=fairy_step --release --output build/move.zip
unzip build/move.zip -d build/site
cp index.html renderer.mjs verify.mjs sprite.wgsl expected.json build/site/
```

Serve `build/site` from localhost or HTTPS with `.mjs` as JavaScript. Open
`index.html` in a WebGPU browser. The page runs both batches and the overflow
check on load. **Run again** creates a new device and fresh Wasm sessions.
An unavailable adapter fails the check. The page has no CPU rendering fallback.
Keep generated files together when replacing or rolling back the site.

## What the checks measure

The first snapshot after a delta of −3 is the little-endian record
`07000000 14000000 08000000 08000000`. The [shader](sprite.wgsl)
maps its top-left pixel coordinates and dimensions to clip space. The
8 × 8 square covers x = 7 through 14 and y = 20 through 27. Pixel (8, 21)
is opaque white and (6, 21) is opaque black.

[Verification](verify.mjs) reads back the first and last vertex records
and all 4,096 RGBA pixels per batch, including [known points](expected.json).
The larger batch adds 998 single-pixel instances and a final 8 × 8 square
at (48, 4). The trap check reaches i32 maximum on a second record, then adds
one. It checks for a Wasm trap, unchanged upload and draw counts, identical
boundary records and an unchanged attachment.

| Instances | Wasm → JS copy | JS → GPU upload | Draws | White pixels |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 16 B | 16 B | 1 | 64 |
| 1,000 | 16,000 B | 16,000 B | 1 | 1,126 |

Each successful tick copies into a reusable Int32Array and calls
[GPUQueue.writeBuffer](https://www.w3.org/TR/webgpu/#dom-gpuqueue-writebuffer)
once. The 16-byte stride is shared by the frame ABI and the instanced vertex
buffer. A separate 16,384-byte texture copy presents the attachment on the
canvas. Each validation readback copies 16,416 bytes to a mapped buffer.
The figures describe logical payload sizes. They exclude driver staging,
initialization and timing. The per-record setup and per-pixel checks run
outside [the rendering path](renderer.mjs).
