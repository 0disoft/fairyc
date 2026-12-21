import {readFileSync} from "node:fs";
import {createHash} from "node:crypto";
import {deepStrictEqual, equal, throws} from "node:assert";
import {inspect, load} from "./fairyc.mjs";
import {verify} from "./verify.mjs";

const record = JSON.parse(readFileSync("build.json"));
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
console.log(rows);
