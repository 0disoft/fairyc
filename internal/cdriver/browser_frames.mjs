// No caller receives a view into linear memory. Old handles capture scalar
// metadata only and check identity even when a new instance reuses generation 1.
function openModule(module) {
    let wasm, seed, current, epoch = 0;
    function start() {
        const instance = new WebAssembly.Instance(module);
        instance.exports._initialize();
        if (instance.exports.fairy_frame_version() !== 1) throw Error("frame ABI mismatch");
        wasm = instance.exports;
        epoch++;
    }
    start();
    const capacity = wasm.fairy_frame_capacity() >>> 0;

    function active() {
        if (!wasm) throw Error("closed frame session");
        if (!current) throw Error("frame session is not initialized");
    }
    function view(offset, bytes) {
        const buffer = wasm.memory.buffer;
        if (!offset || offset % 4 || !bytes || bytes % 16 || bytes !== seed.byteLength ||
            offset > buffer.byteLength || bytes > buffer.byteLength - offset)
            throw new RangeError("invalid frame alignment or extent");
        return new Int32Array(buffer, offset, bytes / 4);
    }
    function publish(generation, initial) {
        const offset = wasm.fairy_frame_offset() >>> 0;
        const bytes = wasm.fairy_frame_bytes() >>> 0;
        if (!generation || generation !== (wasm.fairy_frame_generation() >>> 0))
            throw Error("invalid frame generation");
        const data = view(offset, bytes);
        if (initial) data.set(seed);
        const handle = Object.freeze({
            epoch, generation, offset, bytes,
            copyTo(destination) {
                if (current !== handle) throw Error("stale frame");
                if (!(destination instanceof Int32Array) || destination.length < bytes / 4)
                    throw new RangeError("invalid frame destination");
                Int32Array.prototype.set.call(destination, view(offset, bytes));
                return destination;
            },
        });
        current = handle;
        return handle;
    }
    function initialize() {
        return publish(wasm.fairy_frame_init(seed.length / 4) >>> 0, true);
    }
    function discard() {
        current = undefined;
        wasm = undefined;
    }
    return Object.freeze({
        version: 1, capacity,
        init(records) {
            if (!wasm || current) throw Error("invalid frame initialization");
            if (!(records instanceof Int32Array) || !records.length ||
                records.length % 4 || records.length / 4 > capacity)
                throw new RangeError("expected nonempty four-i32 records within capacity");
            seed = new Int32Array(records);
            try { return initialize(); }
            catch (error) { discard(); seed = undefined; throw error; }
        },
        frame() { active(); return current; },
        tick(delta, expected = current) {
            active();
            if (!Number.isInteger(delta) || delta < -2147483648 || delta > 2147483647)
                throw new RangeError("expected i32 delta");
            try {
                const generation = wasm.fairy_frame_tick(delta, expected === current ? current.generation : 0) >>> 0;
                return generation ? publish(generation, false) : false;
            } catch (error) {
                discard();
                if (error instanceof WebAssembly.RuntimeError) {
                    try { start(); initialize(); }
                    catch (failure) { discard(); seed = undefined; throw failure; }
                } else {
                    seed = undefined;
                }
                throw error;
            }
        },
        grow(pages) {
            active();
            if (!Number.isSafeInteger(pages) || pages <= 0 || pages > maxPages - wasm.memory.buffer.byteLength / 65536)
                throw new RangeError("invalid memory growth");
            return wasm.memory.grow(pages);
        },
        stats() {
            active();
            return Object.freeze({
                epoch, generation: current.generation, pages: wasm.memory.buffer.byteLength / 65536,
                reservedBytes: capacity * 16 * 2, activeBytes: current.bytes * 2,
            });
        },
        shutdown() {
            if (!wasm) return false;
            try { return !!wasm.fairy_frame_shutdown(); }
            finally { discard(); seed = undefined; }
        },
    });
}
