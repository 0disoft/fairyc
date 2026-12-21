// Run against a freshly extracted frames-v2 archive of move_x_v1.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";

const site = pathToFileURL(resolve(process.argv[2]) + "/");
const {load, inspect} = await import(new URL("fairyc.mjs", site));
const bytes = readFileSync(new URL("fairyc.wasm", site));
const url = "data:application/wasm;base64," + bytes.toString("base64");
const module = await inspect(bytes);
const raw = new WebAssembly.Instance(module).exports;
raw._initialize();
assert.equal(raw.fairy_frame_version(), 2);
assert.equal(raw.fairy_frame_init(65537), 0);
assert.equal(raw.fairy_frame_init(1), 1);
assert.equal(raw.fairy_frame_tick_batch(4, 1), 0);
assert.equal(raw.fairy_frame_tick_batch(16, 1), 0);
assert.equal(raw.fairy_frame_tick_batch(8, 0), 0);
assert.equal(raw.fairy_frame_generation(), 1);

// Count crossings while forwarding every call to the real module.
async function countedSession() {
    const original = WebAssembly.Instance;
    const calls = [];
    try {
        WebAssembly.Instance = class {
            constructor(compiled) {
                const real = new original(compiled);
                this.exports = Object.fromEntries(Object.entries(real.exports).map(([name, value]) =>
                    [name, typeof value === "function" ? (...args) => {
                        calls.push(name);
                        return value(...args);
                    } : value]));
            }
        };
        return {session: await load(url), calls};
    } finally {
        WebAssembly.Instance = original;
    }
}

for (const n of [1, 1000, 65536]) {
    const {session, calls} = await countedSession();
    assert.equal(session.capacity, 65536);
    assert.throws(() => session.init(new Int32Array(65537 * 4)), RangeError);
    const records = new Int32Array(n * 4), delta = new Int32Array(n * 2);
    for (let i = 0; i < n; i++) {
        records.set([i, -i, i + 3, i + 7], 4 * i);
        delta.set([i % 13 - 6, 5 - i % 11], 2 * i);
    }
    let previous = session.init(records);
    const result = new Int32Array(records.length);
    for (let k = 0; k < 3; k++) {
        calls.length = 0;
        const frame = session.tickBatch(delta, previous);
        assert.deepEqual(calls, ["fairy_frame_tick_batch"]);
        assert.equal(frame.generation, previous.generation + 1);
        assert.equal(session.tickBatch(delta, previous), false);
        assert.throws(() => previous.copyTo(result), /stale/);
        for (let i = 0; i < n; i++) {
            records[4*i] += delta[2*i];
            records[4*i+1] += delta[2*i+1];
        }
        assert.deepEqual(frame.copyTo(result), records);
        previous = frame;
    }
    for (let i = 0; i < n; i++) {
        records[4*i] = delta[2*i];
        records[4*i+1] = delta[2*i+1];
    }
    calls.length = 0;
    const absolute = session.applyPositions(delta, previous);
    assert.deepEqual(calls, ["fairy_frame_apply_positions"]);
    assert.deepEqual(absolute.copyTo(result), records);
    session.shutdown();
    console.log(n, "records, one Wasm call per delta or absolute update");
}

const session = await load(url);
const initial = session.init(Int32Array.of(10,20,8,8,30,10,6,6));
assert.throws(() => session.tickBatch(Int32Array.of(1,2)), RangeError);
assert.throws(() => session.tickBatch(new Int32Array(6)), RangeError);
assert.equal(session.frame(), initial);
const moved = session.tickBatch(Int32Array.of(-3,0,4,1));
const result = moved.copyTo(new Int32Array(8));
assert.equal(Buffer.from(result.buffer).toString("hex"),
    "07000000140000000800000008000000220000000b0000000600000006000000");
for (const axis of [0, 1]) {
    const other = await load(url);
    const records = Int32Array.of(10,20,8,8,30,10,6,6);
    records[4 + axis] = 2147483647;
    other.init(records);
    const frame = other.tickBatch(Int32Array.of(1,2,0,0));
    records.set([11,22]);
    const delta = Int32Array.of(-3,0,1,1);
    assert.equal(other.tickBatch(delta, moved), false);
    assert.throws(() => other.tickBatch(delta), WebAssembly.RuntimeError);
    const restored = other.frame();
    assert.equal(restored.epoch, frame.epoch + 1);
    assert.throws(() => frame.copyTo(new Int32Array(8)), /stale/);
    assert.equal(other.tickBatch(delta, frame), false);
    assert.deepEqual(restored.copyTo(new Int32Array(8)), records);
    const next = other.tickBatch(Int32Array.of(1,0,0,0), restored);
    records[0]++;
    assert.deepEqual(next.copyTo(new Int32Array(8)), records);
    other.shutdown();
}
session.shutdown();

// A trap on the last coordinate must discard every earlier write.
const full = await load(url);
const all = new Int32Array(4 * full.capacity);
all[all.length - 3] = -2147483648;
const before = full.init(all);
const bad = new Int32Array(2 * full.capacity).fill(-1);
assert.throws(() => full.tickBatch(bad), WebAssembly.RuntimeError);
assert.deepEqual(full.frame().copyTo(new Int32Array(all.length)), all);
assert.equal(full.frame().generation, before.generation);
assert.equal(full.frame().epoch, before.epoch + 1);
assert.equal(full.applyPositions(bad, before), false);
full.shutdown();

// Fail only the replacement allocation after a genuine Wasm overflow.
const broken = await load(url);
const old = broken.init(Int32Array.of(2147483647,0,1,1));
const Instance = WebAssembly.Instance;
const failure = new RangeError("instance allocation failed");
try {
    WebAssembly.Instance = class { constructor() { throw failure; } };
    assert.throws(() => broken.tickBatch(Int32Array.of(1,0)), error =>
        error instanceof AggregateError && error.errors[0] instanceof WebAssembly.RuntimeError &&
        error.errors[1] === failure);
} finally {
    WebAssembly.Instance = Instance;
}
assert.throws(() => broken.frame(), /inactive/);
assert.throws(() => old.copyTo(new Int32Array(4)), /stale/);
assert.throws(() => broken.tickBatch(Int32Array.of(0,0)), /inactive/);
assert.equal(broken.shutdown(), false);
console.log("batch bytes, overflow isolation and recovery passed");
