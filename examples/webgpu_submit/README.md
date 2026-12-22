# WebGPU sprite submission

This language 24 example builds one [FGP1 command list](../../docs/adr/0611-webgpu-sprite-submission.md).
The verifier expects two green rectangles at (7,20) and (40,10). Changes
to the scene require corresponding changes to the independent pixel
expectations. It is an offscreen test with no Worker or swap chain.

## Linux and Chrome

Use a Fairy C development build with experimental emit-webgpu, a C11
compiler, Vulkan, Node, Playwright and Chrome. Set DAWN to the directory
containing include and lib64 in the extracted
[Dawn SDK](https://github.com/google/dawn/releases/tag/v20261218.113410).
The tested Ubuntu Release archive has SHA-256
`977e51bfdd7f49a0cf79c942ea475f4a756084b87584571c0edb7cf86b2cf9fd`.
Dawn is external. Neither SDK nor browser modules are vendored.

From this directory:

```sh
fairyc lock
fairyc experimental emit-webgpu --locked
cat ../webgpu_move_x/sprite.wgsl bindings.wgsl >build/webgpu/scene.wgsl
cc -O2 -std=c11 -Wall -Werror -I"$DAWN/include" dawn.c \
  "$DAWN/lib64/libwebgpu_dawn.a" -l:libstdc++.so.6 -ldl -lm -lpthread -o build/webgpu/render
cd build/webgpu
./render
node ../../check.cjs
```

Ensure Node can resolve playwright, for example via NODE_PATH. The runner
serves only the fixture and two modules on loopback. It opts into Chrome's
experimental WebGPU Vulkan flags for this headless check. It compares the
actual native.rgba digest with browser readback. For Windows build dawn.c
as C11 with the matching Dawn headers, Windows libraries and dependencies,
then run in the directory containing scene.bin and scene.wgsl. The Windows
branch requests D3D12 explicitly. It has not been validated on Windows.

## Lifecycle checks

The native test destroys a device with work outstanding, discards the old
ticket, opens a new device, aborts a map by unmapping, checks repeated
retirement and validates a subsequent capture. The JS test delays completion
notifications, counts explicit buffer and texture destruction, aborts a map,
destroys the device and delivers a stale completion after recovery. The
renderer API returns a ticket and a completion promise immediately. Pass
the token from attach to submit. A lost device requires a fresh attach.
Readback is opt-in.

On Ubuntu amd64, Dawn Vulkan on Intel Graphics ADL GT2 and Chrome
159.0.8154.112 on Intel gen-12lp (non-fallback) both verified all 4096
pixels including alpha. The 16384-byte output SHA-256 was
`f8cdc9e02e2c5f2b3333b13f3d1a43cfa71cdf2e32e86d18b19ebc19a2c6d8d4`.
These checks establish pixel correctness only. Headless Firefox (Playwright
build 1538) returned no WebGPU adapter. Windows D3D12 remains unverified.

## FGP2 persistent rendering

Use the [versioned layout](../../docs/adr/0611-webgpu-sprite-submission.md#fgp2-opt-in-target-and-persistent-uploads)
and concatenate vertex2.wgsl with bindings.wgsl for this profile.
From this directory set FAIRYC to an absolute compiler path and DAWN as
above. The second command needs a live X11 display and Xlib headers.

```sh
out=$(mktemp -d)/fgp2
./verify2.sh "$out"
./present.sh "$out"
```

The first script builds four Fairy packets, compares every native pixel
against the scene and checks Chrome hashes against those captures.
The 129×71 case exercises row padding. The second displays six frames
per size through the Dawn Vulkan swap chain. It uses the same pipeline
and three slots across 64×64, 1280×720, 1920×1080 and 129×71.
Only the verification path maps pixels. The display check observes
successful presentation calls, with no screen capture. X11 display
support here is specific to Linux. Windows retains the D3D12 verifier.

```js
const scene = createScene(firstPacket, shader);
let lost = false;
device.lost.then(() => { lost = true; });
const owner = scene.attach(device, canvas.getContext("webgpu"));
try {
    await scene.submit(owner).done;
    scene.update(owner, largerPacket);
    await scene.submit(owner).done;
} finally {
    if (!lost) scene.detach(owner);
}
```

Here the host tracks `lost` from the device loss notification. Loss
automatically detaches the old owner. Attach a replacement device with
the same context to resume the current packet. For continuous animation,
submit on animation frames and keep at most three outstanding tickets.
A stale completion resolves to null. Capture with `submit(owner,true)`
only for offscreen validation. Each update must advance the revision.

For optional pass timestamps and CPU upload timing, see the
[mixed scene procedure](../scene/README.md#interpreting-evidence).
Use a device requested with timestamp-query to collect GPU time.
Without it the profiling result returns null for gpuMs. A free slot
can retain a larger vertex buffer. The bound range is always the
current packet's validated vertex length.
