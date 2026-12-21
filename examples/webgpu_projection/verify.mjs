import {inspect} from "./fairyc.mjs";
import {createPipeline, createRecordScene} from "./renderer.mjs";

const data = new DataView(new ArrayBuffer(4));
function bits(n) {
    data.setFloat32(0, n);
    return data.getUint32(0);
}
function number(word) {
    data.setUint32(0, word);
    return data.getFloat32(0);
}
function check(ok, label) {
    if (!ok) throw Error(label);
}
function near(actual, expected, tolerance = 0.000002) {
    check(Math.abs(actual - expected) <= tolerance, `${actual} differs from ${expected}`);
}

export async function project(bytes) {
    const module = await inspect(bytes);
    const {exports: api} = await WebAssembly.instantiate(module);
    api._initialize();
    const snapshot = () => [api.memory.buffer.byteLength, api.emscripten_stack_get_current()];
    const before = snapshot();
    const positions = new Int32Array(4000);
    const x = bits(16), y = bits(8), origin = bits(28), height = bits(5);
    const start = performance.now();
    for (let i = 0; i < 1000; i++) {
        const a = bits((i + 1) * Math.PI / 2000);
        positions[i * 4] = api.fairy_x(x, y, a, origin);
        positions[i * 4 + 1] = api.fairy_y(x, y, a, origin, height);
        positions[i * 4 + 2] = positions[i * 4 + 3] = 8;
    }
    const cpuMs = performance.now() - start;
    const after = snapshot();
    check(before[0] === after[0] && before[1] === after[1], "memory or stack drift");
    for (let i = 0; i < 1000; i++) {
        const a = Math.fround((i + 1) * Math.PI / 2000);
        const c = Math.cos(a), s = Math.sin(a);
        near(number(api.fairy_cos(bits(a))), c);
        near(number(api.fairy_sin(bits(a))), s);
        near(positions[i * 4], 16 * c - 8 * s + 28, 0.50001);
        near(positions[i * 4 + 1], 16 * s + 8 * c + 23, 0.50001);
    }
    for (const dx of [-3, 3]) for (const dy of [-4, 4]) {
        near(number(api.fairy_distance(bits(dx), bits(dy))), 5);
        near(number(api.fairy_bearing(bits(dx), bits(dy))), Math.atan2(dy, dx));
    }
    for (const sign of [-1, 1])
        check(api.fairy_x(bits(sign * 1.5), 0, 0, 0) === sign * 2, "pixel tie");
    check(api.fairy_x(0x3effffff, 0, 0, 0) === 0, "below positive half");
    check(api.fairy_x(0xbeffffff, 0, 0, 0) === 0, "above negative half");
    check(positions.slice(-4).join() === "20,39,8,8", "last projection");
    return {positions, cpuMs, before, after, imports: WebAssembly.Module.imports(module),
        exports: WebAssembly.Module.exports(module).map(e => e.name)};
}

export async function verify(canvas, selectedAdapter) {
    const {positions, ...report} = await project(await (await fetch("./fairyc.wasm")).arrayBuffer());
    const adapter = selectedAdapter ?? await navigator.gpu?.requestAdapter();
    check(adapter, "WebGPU adapter required");
    const device = await adapter.requestDevice();
    try {
        const scene = createRecordScene(device, await createPipeline(device), 1, canvas);
        try {
            const start = performance.now();
            for (let i = 0; i < positions.length; i += 4)
                scene.draw(positions.subarray(i, i + 4));
            const submitted = performance.now();
            await device.queue.onSubmittedWorkDone();
            const done = performance.now();
            const {first, pixels, uploads, uploadedBytes, draws} = await scene.capture();
            check(uploads === 1000 && uploadedBytes === 16000 && draws === 1000, "upload totals");
            check(new Int32Array(first.buffer, first.byteOffset, 4).join() === "20,39,8,8", "GPU record");
            for (let i = 0; i < 4096; i++) {
                const x = i % 64, y = Math.floor(i / 64);
                const v = x >= 20 && x < 28 && y >= 39 && y < 47 ? 255 : 0;
                check(pixels[4*i] === v && pixels[4*i+1] === v &&
                    pixels[4*i+2] === v && pixels[4*i+3] === 255, "GPU pixel " + i);
            }
            return {...report, uploads, uploadedBytes, draws, submitMs: submitted - start,
                queueWaitMs: done - submitted, pixelsChecked: 4096, final: [20,39,8,8]};
        } finally { scene.close(); }
    } finally { device.destroy(); }
}
