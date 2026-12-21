// Supply a verified Frames v2 directory and the reviewed Brownie engine build.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";
import {applyCells} from "./positions.mjs";

const [frames, engine] = process.argv.slice(2);
const moduleAt = (dir, file) => import(pathToFileURL(resolve(dir, file)));
const wasm = dir => "data:application/wasm;base64," +
    readFileSync(resolve(dir, "fairyc.wasm")).toString("base64");
const {initial, delta, frameHexLE} = JSON.parse(readFileSync(new URL("fixture.json", import.meta.url)));
const {loadChecked} = await moduleAt(frames, "fairyc.mjs");
const {load} = await moduleAt(engine, "fairyc.mjs");
const {rule} = await moduleAt(engine, "movement.mjs");
const vm = await load(wasm(engine));
const plan = vm.prepare(rule, 5);
assert.equal(plan.status, 0);
assert.equal(plan.bound, 5);
const session = await loadChecked(wasm(frames));
const first = session.init(Int32Array.from(initial.flat()));
const hex = frame => Buffer.from(frame.copyTo(new Int32Array(8)).buffer).toString("hex");
const moved = session.tickBatch(Int32Array.from(delta.flat()), first);
assert.equal(hex(moved), frameHexLE);

// The engine returns six u32 words per axis. Copy both result words only
// after all four rows succeed. A stopped batch may contain a valid prefix.
const output = new Uint32Array(24);
const cells = new Uint8Array(32);
const view = new DataView(cells.buffer);
const scratch = new Int32Array(4);
async function run(records, deltas, budget) {
    const frame = session.applyPositions(Int32Array.from(records.flatMap(r => r.slice(0,2))));
    const before = hex(frame);
    const args = BigInt64Array.from(records.flatMap(([x,y], i) =>
        [x, deltas[i][0], y, deltas[i][1]]), BigInt);
    const result = await vm.batchInto(plan.generation, args, output, budget);
    if (result.stop !== "complete") {
        assert.equal(session.frame(), frame);
        assert.equal(hex(frame), before);
        return result;
    }
    assert.equal(result.completed, 4);
    assert.equal(result.generation, plan.generation);
    for (let i = 0; i < 4; i++) {
        assert.equal(output[6*i+4], 0);
        view.setUint32(8*i, output[6*i], true);
        view.setUint32(8*i+4, output[6*i+1], true);
    }
    assert.equal(hex(applyCells(session, cells, scratch, frame)), frameHexLE);
    return result;
}
assert.equal((await run(initial, delta, 20)).stop, "complete");
const limited = await run(initial, delta, 10);
assert.equal(limited.stop, "fuel");
assert.equal(limited.completed, 2);
const failed = await run([initial[0], [2147483647,10,6,6]], [delta[0], [1,1]], 20);
assert.equal(failed.stop, "rule");
assert.equal(failed.completed, 3);
assert.equal(failed.spent, 14);
assert.deepEqual(Array.from(output.slice(14,17)), [4,49,6]);
assert.equal((await run(initial, delta, 20)).stop, "complete");
assert.ok(session.shutdown());
console.log("Brownie ABI 5 and Frames v2 matched, fuel and overflow prefixes discarded");
