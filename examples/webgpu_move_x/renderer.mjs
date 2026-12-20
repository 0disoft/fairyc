import {load} from "./fairyc.mjs";

const size = 64;
const format = "rgba8unorm";
const pixelBytes = size * size * 4;
const stride = 16;

export async function createPipeline(device) {
    const response = await fetch(new URL("sprite.wgsl", import.meta.url));
    if (!response.ok) throw Error("Could not load sprite.wgsl");
    const module = device.createShaderModule({code: await response.text()});
    return device.createRenderPipelineAsync({
        layout: "auto",
        vertex: {
            module, entryPoint: "vertex",
            buffers: [{arrayStride: stride, stepMode: "instance",
                attributes: [{shaderLocation: 0, offset: 0, format: "sint32x4"}]}],
        },
        fragment: {module, entryPoint: "fragment", targets: [{format}]},
        primitive: {topology: "triangle-list"},
    });
}

export async function createScene(device, pipeline, seed, canvas) {
    const session = await load();
    const frame = session.init(seed);
    const count = frame.bytes / stride;
    const staging = new Int32Array(frame.bytes / 4);
    const scene = createRecordScene(device, pipeline, count, canvas);
    function tick(delta) {
        // A rejected or trapping step exits before the first GPU operation.
        const next = session.tick(delta);
        if (!next) return false;
        next.copyTo(staging);
        return scene.draw(staging);
    }
    function close() {
        session.shutdown();
        scene.close();
    }
    return {tick, capture: scene.capture, close};
}

export function createRecordScene(device, pipeline, count, canvas) {
    if (new Uint8Array(new Uint32Array([1]).buffer)[0] !== 1)
        throw Error("This example requires little-endian typed arrays");
    const bytes = count * stride;
    const records = device.createBuffer({size: bytes,
        usage: GPUBufferUsage.VERTEX | GPUBufferUsage.COPY_DST | GPUBufferUsage.COPY_SRC});
    const color = device.createTexture({size: [size, size], format,
        usage: GPUTextureUsage.RENDER_ATTACHMENT | GPUTextureUsage.COPY_SRC});
    const context = canvas?.getContext("webgpu");
    if (canvas && (!context || canvas.width !== size || canvas.height !== size))
        throw Error("Expected a 64 by 64 WebGPU canvas");
    context?.configure({device, format, usage: GPUTextureUsage.COPY_DST | GPUTextureUsage.RENDER_ATTACHMENT});
    let uploads = 0, uploadedBytes = 0, draws = 0;

    function draw(staging) {
        if (!(staging instanceof Int32Array) || staging.byteLength !== bytes)
            throw Error("Unexpected sprite record buffer");
        device.queue.writeBuffer(records, 0, staging);
        uploads++;
        uploadedBytes += staging.byteLength;
        const encoder = device.createCommandEncoder();
        const pass = encoder.beginRenderPass({colorAttachments: [{
            view: color.createView(), loadOp: "clear", clearValue: [0, 0, 0, 1], storeOp: "store",
        }]});
        pass.setPipeline(pipeline);
        pass.setVertexBuffer(0, records);
        pass.draw(6, count);
        pass.end();
        if (context) encoder.copyTextureToTexture({texture: color},
            {texture: context.getCurrentTexture()}, [size, size]);
        device.queue.submit([encoder.finish()]);
        draws++;
        return true;
    }

    // Validation only. Copy the attachment and the two boundary records in
    // queue order. The render path never waits for a readback.
    async function capture() {
        const read = device.createBuffer({size: pixelBytes + 2 * stride,
            usage: GPUBufferUsage.COPY_DST | GPUBufferUsage.MAP_READ});
        try {
            const encoder = device.createCommandEncoder();
            encoder.copyTextureToBuffer({texture: color}, {buffer: read, bytesPerRow: size * 4}, [size, size]);
            encoder.copyBufferToBuffer(records, 0, read, pixelBytes, stride);
            encoder.copyBufferToBuffer(records, bytes - stride, read, pixelBytes + stride, stride);
            device.queue.submit([encoder.finish()]);
            await read.mapAsync(GPUMapMode.READ);
            const data = new Uint8Array(read.getMappedRange()).slice();
            return {pixels: data.subarray(0, pixelBytes), first: data.subarray(pixelBytes, pixelBytes + stride),
                last: data.subarray(pixelBytes + stride), uploads, uploadedBytes, draws};
        } finally {
            read.destroy();
        }
    }
    function close() {
        records.destroy();
        color.destroy();
    }
    return {draw, capture, close};
}
