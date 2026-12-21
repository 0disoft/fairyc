// The C adapter owns two consecutive fixed-size frames and one input buffer.
function openModule(module) {
    const capacity = 65536, stride = capacity * 16;
    let base, input, bytes, current, closed = false, epoch = 1;
    let wasm = instantiate();

    function instantiate() {
        const exports = new WebAssembly.Instance(module).exports;
        exports._initialize();
        if (exports.fairy_frame_version() !== 2 || (exports.fairy_frame_capacity() >>> 0) !== capacity)
            throw Error("frame ABI mismatch");
        return exports;
    }
    function view(offset, size) {
        const memory = wasm.memory.buffer;
        if (!offset || offset % 4 || offset > memory.byteLength - size)
            throw RangeError("invalid frame buffer");
        return new Int32Array(memory, offset, size / 4);
    }
    function publish(offset, generation) {
        const handle = Object.freeze({
            epoch, generation, offset, bytes,
            copyTo(destination) {
                if (current !== handle) throw Error("stale frame");
                if (!(destination instanceof Int32Array) || destination.length < bytes / 4)
                    throw RangeError("invalid frame destination");
                Int32Array.prototype.set.call(destination, view(offset, bytes));
                return destination;
            },
        });
        current = handle;
        return handle;
    }
    function active() {
        if (closed || !current) throw Error("inactive frame session");
    }
    function initialize(records) {
        bytes = records.length * 4;
        const generation = wasm.fairy_frame_init(records.length / 4) >>> 0;
        base = wasm.fairy_frame_offset() >>> 0;
        input = wasm.fairy_frame_input_offset() >>> 0;
        if (!generation || generation !== (wasm.fairy_frame_generation() >>> 0) ||
            bytes !== wasm.fairy_frame_bytes() ||
            (input < base + stride * 2 && base < input + capacity * 8))
            throw Error("invalid frame layout");
        view(base, stride * 2);
        view(input, capacity * 8);
        view(base, bytes).set(records);
        return publish(base, generation);
    }
    function submit(pairs, expected, update, kind) {
        active();
        if (expected !== current) return false;
        if (!(pairs instanceof Int32Array) || pairs.length !== bytes / 8 || pairs.byteLength !== bytes / 2)
            throw RangeError("expected one i32 " + kind + " pair per record");
        view(input, bytes / 2).set(pairs);
        let generation;
        try {
            generation = update(bytes / 2, current.generation) >>> 0;
        } catch (error) {
            // The adapter swaps only after the entire batch succeeds. Read
            // the old front directly, without calling the trapped instance.
            const offset = current.offset;
            current = undefined;
            closed = true;
            if (error instanceof WebAssembly.RuntimeError) {
                try {
                    const last = view(offset, bytes);
                    wasm = instantiate();
                    epoch++;
                    initialize(last);
                    closed = false;
                } catch (failure) {
                    throw new AggregateError([error, failure], "frame recovery failed");
                }
            }
            throw error;
        }
        if (!generation) return false;
        return publish(current.offset === base ? base + stride : base, generation);
    }
    return Object.freeze({
        version: 2, capacity,
        init(records) {
            if (closed || current) throw Error("invalid frame initialization");
            if (!(records instanceof Int32Array) || !records.length ||
                records.length % 4 || records.length > capacity * 4)
                throw RangeError("expected nonempty four-i32 records within capacity");
            return initialize(records);
        },
        frame() { active(); return current; },
        tickBatch(deltas, expected = current) {
            return submit(deltas, expected, wasm.fairy_frame_tick_batch, "delta");
        },
        applyPositions(positions, expected = current) {
            return submit(positions, expected, wasm.fairy_frame_apply_positions, "position");
        },
        shutdown() {
            if (closed) return false;
            closed = true;
            current = undefined;
            return !!wasm.fairy_frame_shutdown();
        },
    });
}
