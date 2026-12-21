// Run on verified scalar, frames and batch directories built from the same source.
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {readFileSync} from "node:fs";
import {cpus} from "node:os";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";

const root = resolve(process.argv[2]);
const report = {node: process.version, cpu: cpus()[0].model, wasm: {}, sizes: []};
async function profile(name) {
    const dir = resolve(root, name);
    const {loadChecked} = await import(pathToFileURL(resolve(dir, "fairyc.mjs")));
    const bytes = readFileSync(resolve(dir, "fairyc.wasm"));
    report.wasm[name] = createHash("sha256").update(bytes).digest("hex");
    return () => loadChecked("data:application/wasm;base64," + bytes.toString("base64"));
}
const {fairy_step} = await (await profile("scalar"))();
const frames = await profile("frames"), batch = await profile("batch");

function measure(n, left, right) {
    const repetitions = n === 1 ? 1000 : n === 100 ? 20 : 1;
    function sample(fn) {
        const start = process.hrtime.bigint();
        for (let i = 0; i < repetitions; i++) fn();
        return Math.round(Number(process.hrtime.bigint() - start) / repetitions);
    }
    const a = [], b = [];
    for (let i = 0; i < 60; i++) {
        if (i % 2) { a.push(sample(left)); b.push(sample(right)); }
        else { b.push(sample(right)); a.push(sample(left)); }
    }
    function summarize(times) {
        const ns = times.slice(20);
        const sorted = [...ns].sort((x,y) => x-y);
        return {p50: sorted[19], p95: sorted[37], ns};
    }
    return {repetitions, baseline: summarize(a), v2: summarize(b)};
}

for (const n of [1, 100, 1000, 10000, 65536]) {
    const seed = Int32Array.from({length: 4*n}, (_, i) => i);
    const pairs = new Int32Array(2*n);
    const out = new Int32Array(seed.length), reference = seed.slice();
    const v1 = await frames(), uniform = await batch(), varying = await batch();
    for (const session of [v1, uniform, varying]) session.init(seed);
    for (let i = 0; i < pairs.length; i += 2) pairs[i] = 1;
    const commonX = measure(n, () => v1.tick(1).copyTo(reference),
        () => uniform.tickBatch(pairs).copyTo(out));
    assert.deepEqual(out, reference);
    reference.set(seed);
    for (let i = 0; i < pairs.length; i++) pairs[i] = i % 11 - 5;
    const independentXY = measure(n, () => {
        for (let i = 0; i < n; i++) {
            reference[4*i] = fairy_step(reference[4*i], pairs[2*i]);
            reference[4*i+1] = fairy_step(reference[4*i+1], pairs[2*i+1]);
        }
    }, () => varying.tickBatch(pairs).copyTo(out));
    assert.deepEqual(out, reference);
    report.sizes.push({n, commonX, independentXY, v1: v1.stats(), v2: varying.stats()});
    for (const session of [v1, uniform, varying]) assert.ok(session.shutdown());
}

// Instrument one additional tick outside the timing loop. Count explicit JS
// constructions only, excluding engine internals and Wasm allocations.
function count(fn) {
    const original = Int32Array, freeze = Object.freeze;
    const result = {views: 0, handles: 0};
    try {
        globalThis.Int32Array = new Proxy(original, {construct(target, args) {
            result.views++;
            return Reflect.construct(target, args);
        }});
        Object.freeze = obj => {
            if (typeof obj.copyTo === "function") result.handles++;
            return freeze(obj);
        };
        fn();
        return result;
    } finally {
        globalThis.Int32Array = original;
        Object.freeze = freeze;
    }
}
const v1 = await frames(), v2 = await batch();
const output = new Int32Array(4000), input = new Int32Array(2000);
for (const session of [v1, v2]) {
    assert.throws(() => session.init(new Int32Array(65537 * 4)), RangeError);
    session.init(output);
}
report.constructions = {v1: count(() => v1.tick(1).copyTo(output)),
    v2: count(() => v2.tickBatch(input).copyTo(output))};
v1.shutdown();
v2.shutdown();
console.log(JSON.stringify(report));
