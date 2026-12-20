// Run against an unpacked frame bundle, in a browser or with Node and an HTTP URL.
export async function verify(session) {
    function check(condition, label) {
        if (!condition) throw Error(label);
    }
    function rejects(action, type, message) {
        try { action(); }
        catch (error) {
            if (error instanceof type && error.message.includes(message)) return;
            throw error;
        }
        throw Error("expected rejection: " + message);
    }
    check(session.version === 1 && session.capacity === 65536, "frame ABI");
    rejects(() => session.tick(1), Error, "not initialized");
    rejects(() => session.init(new Int32Array(3)), RangeError, "records");
    rejects(() => session.init(new Int32Array(4 * (session.capacity + 1))), RangeError, "records");
    const input = new Int32Array(4000);
    for (let i = 0; i < 1000; i++) input.set([10 + i, 20, 8, 8], 4 * i);
    input[3996] = 2147483647 - 1000;
    const output = new Int32Array(input.length);
    const first = session.init(input);
    input.fill(0);
    rejects(() => session.init(input), Error, "initialization");
    check(first.generation === 1 && first.bytes === 16000 && first.offset % 4 === 0, "initial frame");
    rejects(() => first.copyTo(output.subarray(1)), RangeError, "destination");
    const before = session.stats();
    for (let i = 0; i < 1000; i++) {
        const next = session.tick(1);
        check(next.generation === i + 2, "generation");
        next.copyTo(output);
        check(output[0] === 11 + i && output[3996] === 2147483647 - 999 + i, "fixed tick");
    }
    const after = session.stats();
    check(before.pages === after.pages && before.reservedBytes === after.reservedBytes &&
          before.activeBytes === after.activeBytes && after.activeBytes === 32000, "stable buffers");
    const last = session.frame();
    rejects(() => first.copyTo(output), Error, "stale");
    check(session.tick(1, first) === false && session.frame() === last, "ordinary error");
    rejects(() => session.tick(2147483648), RangeError, "i32");
    check(session.grow(1) === after.pages && session.stats().pages === after.pages + 1, "growth");
    rejects(() => session.grow(256), RangeError, "growth");
    output.fill(0);
    last.copyTo(output);
    check(output[0] === 1010 && output[3996] === 2147483647, "refresh view");
    rejects(() => session.tick(1), WebAssembly.RuntimeError, "");
    rejects(() => last.copyTo(output), Error, "stale");
    rejects(() => first.copyTo(output), Error, "stale");
    const restored = session.frame();
    check(restored.epoch === first.epoch + 1 && restored.generation === 1, "restart");
    restored.copyTo(output);
    check(output[0] === 10 && output[3996] === 2147483647 - 1000, "restore seed");
    check(session.tick(1, first) === false, "prior instance token");
    const final = session.tick(-3);
    final.copyTo(output);
    check(output.slice(0, 4).join() === "7,20,8,8", "recovered tick");
    check(session.shutdown() && !session.shutdown(), "single shutdown");
    rejects(() => final.copyTo(output), Error, "stale");
    rejects(() => session.tick(1), Error, "closed");
    return {before, after, recoveredEpoch: restored.epoch};
}
