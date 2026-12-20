import {createPipeline, createScene} from "./renderer.mjs";

function check(ok, message) {
    if (!ok) throw Error(message);
}

function hex(bytes) {
    return Array.from(bytes, b => b.toString(16).padStart(2, "0")).join("").match(/.{8}/g).join(" ");
}

function records(count) {
    const data = new Int32Array(4 * count);
    data.set([10, 20, 8, 8]);
    // Seed once. The grid stays clear of both boundary rectangles.
    for (let i = 0; i < count - 2; i++) {
        const offset = (i + 1) * 4;
        data[offset] = 20 + 2 * (i % 23) + (Math.floor(i / 23) % 2);
        data[offset + 1] = 15 + Math.floor(i / 23);
        data[offset + 2] = data[offset + 3] = 1;
    }
    if (count > 1) data.set([51, 4, 8, 8], data.length - 4);
    return data;
}

async function verifyBatch(device, pipeline, expected, count, canvas) {
    const scene = await createScene(device, pipeline, records(count), canvas);
    try {
        check(scene.tick(expected.delta), "Step rejected");
        const {pixels, first, last, uploads, uploadedBytes, draws} = await scene.capture();
        check(uploads === 1 && uploadedBytes === 16 * count && draws === 1, "Batch count mismatch");
        check(hex(first) === expected.first, "First record: " + hex(first));
        check(hex(last) === (count === 1 ? expected.first : expected.last1000), "Last record: " + hex(last));
        function pixel([x,y], value) {
            const i = (y * 64 + x) * 4;
            check(pixels[i] === value && pixels[i+1] === value && pixels[i+2] === value &&
                pixels[i+3] === 255, "Unexpected pixel at (" + x + ", " + y + ")");
        }
        for (const point of expected.white) pixel(point, 255);
        for (const point of expected.black) pixel(point, 0);
        if (count === 1000) {
            for (const point of expected.white1000) pixel(point, 255);
            for (const point of expected.black1000) pixel(point, 0);
        }
        let white = 0;
        for (let y = 0; y < 64; y++) {
            for (let x = 0; x < 64; x++) {
                const square = x >= 7 && x < 15 && y >= 20 && y < 28;
                const lastSquare = x >= 48 && x < 56 && y >= 4 && y < 12;
                const grid = y >= 15 && y <= 58 && x >= 17 && x <= (y === 58 ? 34 : 62) && (x + y) % 2 === 0;
                const lit = square || (count === 1000 && (lastSquare || grid));
                pixel([x, y], lit ? 255 : 0);
                if (lit) white++;
            }
        }
        check(white === (count === 1 ? 64 : 1126), "Unexpected white pixel count: " + white);
        return {count, first: hex(first), last: hex(last), white, uploads, uploadedBytes, draws};
    } finally { scene.close(); }
}

async function verifyTrap(device, pipeline) {
    const scene = await createScene(device, pipeline, new Int32Array([6,20,8,8, 2147483646,0,1,1]));
    try {
        check(scene.tick(1), "Could not seed trap test");
        const before = await scene.capture();
        check(new DataView(before.last.buffer, before.last.byteOffset).getInt32(0, true) === 2147483647,
            "Expected i32 maximum");
        let trapped = false;
        try { scene.tick(1); }
        catch (error) {
            if (!(error instanceof WebAssembly.RuntimeError)) throw error;
            trapped = true;
        }
        check(trapped, "Missing overflow trap");
        const after = await scene.capture();
        check(after.uploads === 1 && after.draws === 1 && hex(after.first) === hex(before.first) &&
            hex(after.last) === hex(before.last) && after.pixels.every((v, i) => v === before.pixels[i]),
            "A failed tick changed the published frame");
    } finally { scene.close(); }
}

export async function verify(device, canvases) {
    const response = await fetch(new URL("expected.json", import.meta.url));
    if (!response.ok) throw Error("Missing expected.json");
    const expected = await response.json();
    device.pushErrorScope("validation");
    let results;
    try {
        const pipeline = await createPipeline(device);
        results = [
            await verifyBatch(device, pipeline, expected, 1, canvases[0]),
            await verifyBatch(device, pipeline, expected, 1000, canvases[1]),
        ];
        await verifyTrap(device, pipeline);
    } finally {
        const error = await device.popErrorScope();
        if (error) throw Error(error.message);
    }
    return results;
}
