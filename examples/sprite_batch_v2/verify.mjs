import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";
import {applyCells} from "./positions.mjs";

const site = pathToFileURL(resolve(process.argv[2]) + "/");
const {load} = await import(new URL("fairyc.mjs", site));
const wasm = readFileSync(new URL("fairyc.wasm", site));
const url = "data:application/wasm;base64," + wasm.toString("base64");
const {initial, delta, expected, frameHexLE} = JSON.parse(
    readFileSync(new URL("fixture.json", import.meta.url), "utf8"));
const records = Int32Array.from(initial.flat());
const snapshot = frame => frame.copyTo(new Int32Array(records.length));
const session = await load(url);
const first = session.init(records);
const moved = session.tickBatch(Int32Array.from(delta.flat()), first);
const computed = snapshot(moved);
assert.deepEqual(computed, Int32Array.from(expected.flat()));
assert.equal(Buffer.from(computed.buffer).toString("hex"), frameHexLE);

// Simulate a completed external rules batch in a slice of a larger byte buffer.
const cells = new Uint8Array(48).subarray(8, 40);
const input = new DataView(cells.buffer, cells.byteOffset, cells.byteLength);
[7n, 20n, 34n, 11n].forEach((value, i) => input.setBigInt64(i * 8, value, true));
const scratch = new Int32Array(4);
const reset = session.applyPositions(Int32Array.of(10,20,30,10), moved);
assert.deepEqual(snapshot(reset), records);
const applied = applyCells(session, cells, scratch, reset);
assert.deepEqual(snapshot(applied), computed);
assert.equal(applied.generation, reset.generation + 1);
assert.equal(session.applyPositions(scratch, reset), false);
assert.throws(() => reset.copyTo(records), /stale/);
const repeat = applyCells(session, cells, scratch);
assert.deepEqual(snapshot(repeat), computed);
assert.equal(repeat.generation, applied.generation + 1);

for (const invalid of [new Int32Array(2), new Int32Array(6), cells, new BigInt64Array(4)])
    assert.throws(() => session.applyPositions(invalid), RangeError);
assert.throws(() => applyCells(session, cells.subarray(8), scratch), RangeError);
for (const value of [2147483648n, -2147483649n]) {
    input.setBigInt64(16, value, true);
    assert.throws(() => applyCells(session, cells, scratch), /outside i32 at cell 2/);
}
assert.equal(session.frame(), repeat);
assert.deepEqual(snapshot(repeat), computed);
input.setBigInt64(0, -2147483648n, true);
input.setBigInt64(16, 2147483647n, true);
const limits = applyCells(session, cells, scratch);
assert.deepEqual(snapshot(limits), Int32Array.of(-2147483648,20,8,8,2147483647,11,6,6));
const lastSuccess = snapshot(limits);
let previous = limits;
for (let i = 0; i < 2; i++) {
    assert.throws(() => session.tickBatch(Int32Array.of(1,0,1,1), previous), WebAssembly.RuntimeError);
    const restored = session.frame();
    assert.equal(restored.epoch, previous.epoch + 1);
    assert.equal(restored.generation, first.generation);
    assert.deepEqual(snapshot(restored), lastSuccess);
    assert.throws(() => snapshot(previous), /stale/);
    assert.equal(session.applyPositions(scratch, previous), false);
    assert.equal(session.tickBatch(Int32Array.of(0,0,0,0), first), false);
    previous = restored;
}
assert.deepEqual(snapshot(session.applyPositions(Int32Array.of(7,20,34,11), previous)), computed);
session.shutdown();
assert.throws(() => session.applyPositions(scratch), /inactive/);
console.log("delta and absolute frames matched", frameHexLE);
