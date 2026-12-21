// Run with the extracted sprite_batch_v2 archive.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";

const site = pathToFileURL(resolve(process.argv[2]) + "/");
const {load} = await import(new URL("fairyc.mjs", site));
const bytes = readFileSync(new URL("fairyc.wasm", site));
const url = "data:application/wasm;base64," + bytes.toString("base64");
const session = await load(url);
const other = await load(url);
const records = Int32Array.of(10,20,8,8,30,10,6,6);
const delta = Int32Array.of(-3,0,4,1);
const snapshot = frame => frame.copyTo(new Int32Array(records.length));

assert.throws(() => session.stats(), /inactive/);
assert.throws(() => session.grow(1), /inactive/);
const initial = session.init(records);
const foreign = other.init(records);
const start = session.stats();
assert(Object.isFrozen(start));
assert.deepEqual(start, {epoch:1, generation:1, pages:256, maxPages:512,
    reservedBytes:2621440, activeBytes:80});
assert.deepEqual(foreign.generation, initial.generation);
assert.equal(session.tickBatch(delta, foreign), false);
assert.equal(session.applyPositions(delta, foreign), false);
assert.equal(session.frame(), initial);
assert.deepEqual(snapshot(initial), records);

for (const count of [-1,0,0.5,NaN,Infinity,257,Number.MAX_SAFE_INTEGER,"1"])
    assert.throws(() => session.grow(count), RangeError);
assert.deepEqual(session.stats(), start);
assert.equal(session.grow(1), 256);
assert.equal(session.frame(), initial);
assert.deepEqual(snapshot(initial), records);
const moved = session.tickBatch(delta, initial);
const expected = Int32Array.of(7,20,8,8,34,11,6,6);
assert.deepEqual(snapshot(moved), expected);
assert.equal(session.grow(255), 257);
assert.equal(session.stats().pages, 512);
assert.throws(() => session.grow(1), RangeError);
assert.deepEqual(snapshot(moved), expected);
assert.throws(() => snapshot(initial), /stale/);
assert.deepEqual(other.stats(), start);

const short = Int32Array.of(1,2);
Object.defineProperties(short, {length:{value:4}, byteLength:{value:16}});
const detached = new Int32Array(4);
structuredClone(detached.buffer, {transfer:[detached.buffer]});
for (const invalid of [short, detached, new Int32Array(5), new Uint32Array(4)]) {
    assert.throws(() => session.tickBatch(invalid), RangeError);
    assert.throws(() => session.applyPositions(invalid), RangeError);
}
assert.equal(session.frame(), moved);
assert.deepEqual(snapshot(moved), expected);
const positions = Int32Array.of(7,20,2147483647,11);
const last = session.applyPositions(positions);
assert.throws(() => session.tickBatch(delta), WebAssembly.RuntimeError);
const recovered = session.frame();
assert.deepEqual(session.stats(), {...start, epoch:2});
assert.deepEqual(snapshot(recovered), Int32Array.of(7,20,8,8,2147483647,11,6,6));
assert.equal(session.tickBatch(delta, last), false);
assert.equal(session.applyPositions(positions, initial), false);
assert.equal(session.grow(1), 256);
const reset = session.applyPositions(Int32Array.of(10,20,30,10), recovered);
assert.deepEqual(snapshot(reset), records);
assert.equal(session.shutdown(), true);
assert.equal(session.shutdown(), false);
assert.throws(() => snapshot(reset), /stale/);
assert.throws(() => session.init(records), /initialization/);
for (const op of [() => session.frame(), () => session.stats(), () => session.grow(1),
    () => session.tickBatch(delta), () => session.applyPositions(positions)])
    assert.throws(op, /inactive/);
assert.deepEqual(snapshot(other.tickBatch(delta, foreign)), expected);
other.shutdown();

const full = await load(url);
const n = full.capacity;
full.init(new Int32Array(4*n));
const pairs = new Int32Array(2*n).fill(1);
const before = full.stats();
assert.equal(before.activeBytes, before.reservedBytes);
for (let i = 0; i < 32; i++) full.tickBatch(pairs);
assert.deepEqual(full.stats(), {...before, generation:33});
const result = full.frame().copyTo(new Int32Array(4*n));
assert.deepEqual(result.slice(-4), Int32Array.of(32,32,0,0));
full.shutdown();

// Override just one reported offset to check layout rejection before seeding.
const Instance = WebAssembly.Instance;
for (const invalid of [() => 0, () => 3, wasm => wasm.fairy_frame_offset(),
    wasm => wasm.memory.buffer.byteLength - 4]) {
    let raw, bad;
    try {
        WebAssembly.Instance = class {
            constructor(module) {
                raw = new Instance(module).exports;
                this.exports = {...raw, fairy_frame_input_offset: () => invalid(raw)};
            }
        };
        bad = await load(url);
    } finally {
        WebAssembly.Instance = Instance;
    }
    assert.throws(() => bad.init(records), /invalid frame/);
    const front = new Int32Array(raw.memory.buffer, raw.fairy_frame_offset(), records.length);
    assert.deepEqual(front, new Int32Array(records.length));
    assert.throws(() => bad.frame(), /inactive/);
    assert.throws(() => bad.init(records), /initialization/);
}
console.log("frame layout, growth, recovery, session isolation and shutdown passed");
