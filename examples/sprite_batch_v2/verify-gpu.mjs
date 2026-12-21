import {loadChecked} from "./fairyc.mjs";
import {createPipeline, createRecordScene} from "./renderer.mjs";
import {applyCells} from "./positions.mjs";

function check(ok, message) {
    if (!ok) throw Error(message);
}

function checkCapture(capture, fixture, draws) {
    const {pixels, first, last, uploads, uploadedBytes} = capture;
    check(uploads === draws && capture.draws === draws && uploadedBytes === draws * 32,
        "Expected one upload and draw per accepted batch");
    const hex = [...first, ...last].map(v => v.toString(16).padStart(2, "0")).join("");
    check(hex === fixture.frameHexLE, "GPU records differ from the 32-byte fixture");
    function pixel(x, y, value) {
        const i = (y * 64 + x) * 4;
        check(pixels[i] === value && pixels[i+1] === value &&
            pixels[i+2] === value && pixels[i+3] === 255, "Pixel mismatch at " + x + "," + y);
    }
    pixel(8, 21, 255);
    pixel(35, 12, 255);
    pixel(6, 21, 0);
    let white = 0;
    for (let y = 0; y < 64; y++) {
        for (let x = 0; x < 64; x++) {
            const inside = fixture.expected.some(([left, top, w, h]) =>
                x >= left && x < left + w && y >= top && y < top + h);
            pixel(x, y, inside ? 255 : 0);
            if (inside) white++;
        }
    }
    check(white === 100, "Expected 64 + 36 white pixels");
    return {draws, uploads, uploadedBytes, white, pixelsChecked: 4096};
}

async function run(device, canvas, fixture) {
    const pipeline = await createPipeline(device);
    const session = await loadChecked();
    let scene;
    try {
        const initial = session.init(Int32Array.from(fixture.initial.flat()));
        scene = createRecordScene(device, pipeline, 2, canvas);
        const staging = new Int32Array(8);
        function draw(frame) {
            check(frame, "Frame rejected");
            scene.draw(frame.copyTo(staging));
        }
        const delta = Int32Array.from(fixture.delta.flat());
        draw(session.tickBatch(delta, initial));
        const moved = checkCapture(await scene.capture(), fixture, 1);

        // Rewind the CPU records so that a no-op absolute update cannot pass.
        const reset = session.applyPositions(Int32Array.from(fixture.initial.flatMap(row => row.slice(0, 2))));
        const cells = new Uint8Array(32);
        const words = new DataView(cells.buffer);
        [7n,20n,34n,11n].forEach((value, i) => words.setBigInt64(i*8, value, true));
        const absolute = applyCells(session, cells, new Int32Array(4), reset);
        draw(absolute);
        const applied = checkCapture(await scene.capture(), fixture, 2);

        // The first row succeeds and the third axis overflows. Never upload
        // a failed tick. Read the attachment again before drawing recovery.
        let trapped = false;
        try {
            draw(session.tickBatch(Int32Array.of(-3,0,2147483647,1), absolute));
        } catch (error) {
            if (!(error instanceof WebAssembly.RuntimeError)) throw error;
            trapped = true;
        }
        check(trapped, "Expected checked i32 overflow");
        const unchanged = checkCapture(await scene.capture(), fixture, 2);
        const recovered = session.frame();
        check(recovered.epoch === absolute.epoch + 1, "Expected a replacement instance");
        check(session.tickBatch(delta, absolute) === false, "Accepted pre-trap handle");
        draw(recovered);
        const restored = checkCapture(await scene.capture(), fixture, 3);
        return {moved, applied, unchanged, restored};
    } finally {
        session.shutdown();
        scene?.close();
    }
}

export async function verifySprites(canvas, adapter) {
    const response = await fetch(new URL("fixture.json", import.meta.url));
    check(response.ok, "Missing sprite fixture");
    const fixture = await response.json();
    const device = await adapter.requestDevice();
    try {
        device.pushErrorScope("validation");
        const result = await run(device, canvas, fixture);
        const error = await device.popErrorScope();
        if (error) throw error;
        return result;
    } finally {
        device.destroy();
    }
}
