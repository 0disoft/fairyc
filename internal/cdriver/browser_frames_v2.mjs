// Read the actual view length, even for subclasses with shadowed properties.
const typedArray = Object.getPrototypeOf(Int32Array.prototype);
const arrayTag = Object.getOwnPropertyDescriptor(typedArray, Symbol.toStringTag).get;
const arrayLength = Object.getOwnPropertyDescriptor(typedArray, "length").get;
function i32Length(value) {
    return arrayTag.call(value) === "Int32Array" ? arrayLength.call(value) : 0;
}

// The C adapter owns two consecutive fixed-size frames and one input buffer.
function openModule(module) {
    const capacity = 65536, stride = capacity * 16;
    const pageSize = 65536, inputCapacity = capacity * 8;
    let base, input, inputView, bytes, current, epoch = 1;
    let wasm = instantiate();

    function instantiate() {
        const exports = new WebAssembly.Instance(module).exports;
        exports._initialize();
        if (exports.fairy_frame_version() !== 2 || (exports.fairy_frame_capacity() >>> 0) !== capacity)
            throw Error("frame ABI mismatch");
        return exports;
    }
    function discard() {
        current = inputView = wasm = module = undefined;
    }
    function view(offset, size) {
        const memory = wasm.memory.buffer;
        if (!offset || offset % 4 || size <= 0 || size % 4 || offset > memory.byteLength - size)
            throw RangeError("invalid frame buffer");
        return new Int32Array(memory, offset, size / 4);
    }
    function publish(offset, generation) {
        const handle = Object.freeze({
            epoch, generation, offset, bytes,
            copyTo(destination) {
                if (current !== handle) throw Error("stale frame");
                if (i32Length(destination) < bytes / 4)
                    throw RangeError("invalid frame destination");
                Int32Array.prototype.set.call(destination, view(offset, bytes));
                return destination;
            },
        });
        current = handle;
        return handle;
    }
    function active() {
        if (!wasm || !current) throw Error("inactive frame session");
    }
    function initialize(records) {
        bytes = i32Length(records) * 4;
        const generation = wasm.fairy_frame_init(bytes / 16) >>> 0;
        base = wasm.fairy_frame_offset() >>> 0;
        input = wasm.fairy_frame_input_offset() >>> 0;
        if (!generation || generation !== (wasm.fairy_frame_generation() >>> 0) ||
            bytes !== wasm.fairy_frame_bytes() ||
            (input < base + stride * 2 && base < input + inputCapacity))
            throw Error("invalid frame layout");
        view(base, stride * 2);
        view(input, inputCapacity);
        inputView = view(input, bytes / 2);
        view(base, bytes).set(records);
        return publish(base, generation);
    }
    function submit(pairs, expected, absolute) {
        active();
        if (expected !== current) return false;
        if (i32Length(pairs) !== bytes / 8)
            throw RangeError("expected one i32 " + (absolute ? "position" : "delta") + " pair per record");
        if (inputView.buffer !== wasm.memory.buffer) inputView = view(input, bytes / 2);
        inputView.set(pairs);
        const update = absolute ? wasm.fairy_frame_apply_positions : wasm.fairy_frame_tick_batch;
        let generation;
        try {
            generation = update(bytes / 2, current.generation) >>> 0;
        } catch (error) {
            // The adapter swaps only after the entire batch succeeds. Read
            // the old front directly, without calling the trapped instance.
            const offset = current.offset;
            current = inputView = undefined;
            if (error instanceof WebAssembly.RuntimeError) {
                try {
                    const last = view(offset, bytes);
                    wasm = instantiate();
                    epoch++;
                    initialize(last);
                } catch (failure) {
                    discard();
                    throw new AggregateError([error, failure], "frame recovery failed");
                }
            } else {
                discard();
            }
            throw error;
        }
        if (!generation) return false;
        return publish(current.offset === base ? base + stride : base, generation);
    }
    return Object.freeze({
        version: 2, capacity,
        init(records) {
            if (!wasm || current) throw Error("invalid frame initialization");
            const length = i32Length(records);
            if (!length || length % 4 || length > capacity * 4)
                throw RangeError("expected nonempty four-i32 records within capacity");
            try { return initialize(records); }
            catch (error) { discard(); throw error; }
        },
        frame() { active(); return current; },
        tickBatch(deltas, expected = current) {
            return submit(deltas, expected, false);
        },
        applyPositions(positions, expected = current) {
            return submit(positions, expected, true);
        },
        grow(count) {
            active();
            const memory = wasm.memory;
            if (!Number.isSafeInteger(count) || count <= 0 ||
                count > maxPages - memory.buffer.byteLength / pageSize)
                throw RangeError("invalid memory growth");
            const previous = memory.grow(count);
            inputView = view(input, bytes / 2);
            return previous;
        },
        stats() {
            active();
            return Object.freeze({
                epoch, generation: current.generation,
                pages: wasm.memory.buffer.byteLength / pageSize, maxPages,
                reservedBytes: 2 * stride + inputCapacity,
                activeBytes: 2 * bytes + bytes / 2,
            });
        },
        shutdown() {
            if (!wasm) return false;
            try { return !!wasm.fairy_frame_shutdown(); }
            finally { discard(); }
        },
    });
}
