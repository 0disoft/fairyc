// Check a trusted local build after verifying its independent bindings record.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";

const root = pathToFileURL(resolve(process.argv[2]) + "/");
const read = file => readFileSync(new URL(file, root));
const {inspectChecked, loadChecked} = await import(new URL("fairyc.mjs", root));
const bindings = JSON.parse(read("bindings.json"));
const build = JSON.parse(read("build.json"));
assert.equal(bindings.schema, "fairyc.browser-bindings/v2");
assert.equal(bindings.profile, "frames-v2");
assert.equal(build.schema, "fairyc.browser-frames/v2");
assert.deepEqual(bindings.functions.map(fn => fn.symbol), build.exports);
assert.deepEqual(read("fairyc.d.ts"), read("fairyc.d.mts"));
const wasm = read("fairyc.wasm");
await inspectChecked(wasm);
// A valid custom section changes the digest without changing the ABI.
await assert.rejects(inspectChecked(Buffer.concat([wasm, Buffer.from([0,2,1,97])])),
    /digest mismatch/);
// Swap two export names with different argument counts.
const names = ["fairy_frame_init","fairy_frame_offset"].map(name => Buffer.from(name));
const edits = names.map((name,i) => {
    const offset = wasm.indexOf(name);
    assert(offset > 0);
    assert.equal(wasm[offset-1],name.length);
    return {offset, name, replacement:names[1-i]};
}).sort((a,b) => a.offset - b.offset);
let cursor = 0;
const parts = [];
for (const {offset,name,replacement} of edits) {
    parts.push(wasm.subarray(cursor,offset-1),Buffer.from([replacement.length]),replacement);
    cursor = offset + name.length;
}
const swapped = Buffer.concat([...parts,wasm.subarray(cursor)]);
assert(WebAssembly.validate(swapped));
await assert.rejects(inspectChecked(swapped), /signature mismatch/);

const session = await loadChecked("data:application/wasm;base64," + wasm.toString("base64"));
assert.equal(session.version, 2);
assert.equal(session.fairy_step, undefined);
assert.equal(session.tick, undefined);
const frame = session.init(Int32Array.of(10,20,8,8));
const moved = session.tickBatch(Int32Array.of(-3,0),frame);
assert.deepEqual(moved.copyTo(new Int32Array(4)),Int32Array.of(7,20,8,8));
assert.equal(session.applyPositions(Int32Array.of(9,8),frame),false);
session.grow(1);
assert.equal(session.stats().maxPages,512);
const latest = session.applyPositions(Int32Array.of(9,8),moved);
assert.deepEqual(latest.copyTo(new Int32Array(4)),Int32Array.of(9,8,8,8));
assert(session.shutdown());
console.log("checked bindings, digest and Wasm signatures passed");
