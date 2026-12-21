async function openModule(module) {
    const {exports: e} = await WebAssembly.instantiate(module);
    e.emscripten_stack_init();
    const base = e.emscripten_stack_get_base() >>> 0;
    const end = e.emscripten_stack_get_end() >>> 0;
    if (end !== 0 || base !== stackBytes || base !== (e.emscripten_stack_get_current() >>> 0) ||
        e.memory.buffer.byteLength !== pages * 65536) throw Error("unexpected engine limits");
    e.__set_stack_limits(base, 16);
    e._initialize();
    const generation = () => e.fairy_generation() >>> 0;
    const diagnostic = () => ({error:e.fairy_event(4) >>> 0, offset:e.fairy_event(3) >>> 0});
    function prepare(text, fuel) {
        if (typeof text !== "string" || text.length > 65536 ||
            !Number.isInteger(fuel) || fuel < 1 || fuel > 16000000) throw RangeError("invalid source or fuel");
        const bytes = new TextEncoder().encode(text);
        if (bytes.length > e.fairy_begin()) throw RangeError("source exceeds 65536 bytes");
        for (let i=0; i<bytes.length; i++)
            if (e.fairy_push(bytes[i]) !== i+1) throw Error("source copy failed");
        const status = e.fairy_prepare(fuel);
        return {status, generation:generation(), bound:e.fairy_bound(), ...diagnostic()};
    }
    function tick(plan, x, dx) {
        if (!Number.isInteger(plan) || plan <= 0 || plan > 0xffffffff ||
            (x|0)!==x || (dx|0)!==dx) throw RangeError("expected generation and two i32 cells");
        const status = e.fairy_tick(plan, x, dx);
        if (status) throw Error("tick rejected: " + status);
        const {error, offset} = diagnostic();
        const value = e.fairy_event(0);
        if (!error && e.fairy_event(1) !== (value >> 31)) throw Error("noncanonical i32");
        return {outcome:error === 40 ? "fail" : error ? "trap" : "return",
            x:error ? x : value, error, offset, fuel_used:e.fairy_event(2), generation:generation()};
    }
    function roundtrip(value) {
        if (typeof value !== "bigint" || BigInt.asIntN(64,value)!==value) throw RangeError("expected i64");
        return e.fairy_roundtrip(value);
    }
    const limits = Object.freeze({memoryBytes:e.memory.buffer.byteLength, stackBytes:base-end});
    return Object.freeze({prepare, tick, roundtrip, limits, batchInto:bindBatch(e)});
}

// Only ordinary, fixed-size caller buffers may cross the Worker boundary.
export const batchCapacity = 4096;
export function checkBatch(input, output, budget) {
    if (!(input instanceof BigInt64Array) || !(output instanceof Uint32Array) ||
        !(input.buffer instanceof ArrayBuffer) || !(output.buffer instanceof ArrayBuffer) ||
        input.buffer.resizable || output.buffer.resizable || input.buffer === output.buffer)
        throw TypeError("expected separate fixed BigInt64Array and Uint32Array buffers");
    const count = input.length / 2;
    if (!Number.isInteger(count) || count < 1 || count > batchCapacity || output.length < count * 6)
        throw RangeError("invalid batch length or output capacity");
    if (!Number.isInteger(budget) || budget < 0 || budget > 0xffffffff)
        throw RangeError("expected u32 Fuel budget");
    return count;
}

function bindBatch(e) {
    const memory = e.memory.buffer;
    const src = e.fairy_inputs() >>> 0, dst = e.fairy_outputs() >>> 0;
    const srcEnd = src + batchCapacity * 16, dstEnd = dst + 8 + batchCapacity * 24;
    if (e.fairy_capacity() !== batchCapacity || src < stackBytes || dst < stackBytes ||
        src % 8 || dst % 4 || srcEnd > memory.byteLength || dstEnd > memory.byteLength ||
        (src < dstEnd && dst < srcEnd) || new Uint8Array(new Uint32Array([1]).buffer)[0] !== 1)
        throw Error("invalid batch layout");
    const cells = new BigInt64Array(memory, src, 2 * batchCapacity);
    const words = new Uint32Array(memory, dst, 2 + 6 * batchCapacity);
    const stops = {0:"complete", 1:"argument", 2:"fuel", 7:"rule"};
    return function batchInto(plan, input, output, budget) {
        const count = checkBatch(input, output, budget);
        if (!Number.isInteger(plan) || plan < 1 || plan > 0xffffffff) throw RangeError("generation");
        cells.set(input);
        const status = e.fairy_batch(plan, count, budget);
        const completed = words[0], spent = words[1], stop = stops[status];
        if (!stop || completed > count || spent > budget || (status === 0 && completed !== count))
            throw Error("batch rejected: " + status);
        output.set(words.subarray(2, 2 + completed * 6));
        return {generation:plan, completed, spent, stop};
    };
}
