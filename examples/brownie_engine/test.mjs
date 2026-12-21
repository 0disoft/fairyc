import {readFileSync} from "node:fs";
import {createHash} from "node:crypto";
import {deepStrictEqual, equal, throws} from "node:assert";
import {inspect, load} from "./fairyc.mjs";
import {verify,cellCases} from "./verify.mjs";

const record = JSON.parse(readFileSync("build.json"));
const profile = JSON.parse(readFileSync("engine-profile.json"));
equal(record.engineSHA256,profile.engineSHA256);
equal(record.engineVersion,profile.version);
equal(record.compiledSDK,profile.compiledSDK);
deepStrictEqual(record.imports,[]);
for (const name of ["engine-profile.json",...Object.keys(profile.inputs)])
    equal(createHash("sha256").update(readFileSync(name)).digest("hex"),record.sha256[name],name);
if (record.mode === "archive") {
    const archive = "libbrownie_move.a";
    equal(createHash("sha256").update(readFileSync(archive)).digest("hex"),record.sha256[archive]);
    equal(record.args[0],archive);
    equal(record.compile.length,profile.sources.length);
} else equal(record.mode,"source");
for (const file of ["fairyc.wasm","fairyc.mjs","client.mjs","worker.mjs","movement.mjs"])
    equal(createHash("sha256").update(readFileSync(file)).digest("hex"),record.sha256[file],file);
const bytes = readFileSync("fairyc.wasm");
const {exports: e} = await WebAssembly.instantiate(await inspect(bytes));
equal(e.memory.buffer.byteLength, record.memoryBytes);
equal(e.memory.buffer instanceof ArrayBuffer, true);
throws(() => e.memory.grow(1), RangeError);
const url = "data:application/wasm;base64," + bytes.toString("base64");
deepStrictEqual((await load(url)).limits, {memoryBytes:record.memoryBytes, stackBytes:record.stackBytes});
const rows = await verify(url, process.argv[2] && readFileSync(process.argv[2],"utf8"));
if (process.argv[3]) deepStrictEqual(rows,readFileSync(process.argv[3],"utf8").trim().split("\n").map(line=>JSON.parse(line)));
if (process.argv[4]) {
    const native = readFileSync(process.argv[4],"utf8").trim().split(/\s+/).map(BigInt);
    deepStrictEqual(native,cellCases);
    const session = await load(url);
    deepStrictEqual(cellCases.map(n=>session.roundtrip(n)),native);
}
console.log(rows);

// Advance a monotonic test clock between real synchronous Wasm calls.
const {createMovement} = await import("./movement.mjs");
const {rejects} = await import("node:assert/strict");
const {mock} = await import("node:test");
const game = await createMovement({url});
try {
    const x = new Int32Array([10,20]), dx = new Int32Array([1,2]);
    for (const grouped of [false,true]) {
        let now = 0;
        const clock = mock.method(performance,"now",()=>now++);
        try {
            // For a batch the last check expires at publication. For two
            // scalar calls the shared budget expires after the second call.
            await rejects(game.advance(x,dx,new Uint8Array(2),10,
                {grouped,tickTimeoutMs:grouped ? 3 : 4}),{name:"TimeoutError"});
            deepStrictEqual([...x],[10,20]);
        } finally { clock.mock.restore(); }
    }
    await game.advance(x,dx,new Uint8Array(2),10);
    deepStrictEqual([...x],[11,22]);
} finally { game.close(); }
