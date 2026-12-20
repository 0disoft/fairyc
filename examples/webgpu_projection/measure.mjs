import {readFileSync} from "node:fs";
import {gzipSync} from "node:zlib";
import {createHash} from "node:crypto";
import {project} from "./build/site/verify.mjs";

const read = name => readFileSync(new URL("./build/site/" + name, import.meta.url));
const record = JSON.parse(read("build.json"));
for (const file of ["exports.c", "fairyc_exports.h", "fairyc.wasm", "fairyc.mjs"]) {
    const digest = record.sha256[file];
    if (createHash("sha256").update(read(file)).digest("hex") !== digest)
        throw Error("artifact mismatch " + file);
}
const wasm = read("fairyc.wasm");
const {positions, ...report} = await project(wasm);
if (report.before[0] !== record.memoryBytes) throw Error("initial memory mismatch");
console.log(JSON.stringify({...report, emcc: record.emcc, stackBytes: record.stackBytes,
    wasmBytes: wasm.length, gzipBytes: gzipSync(wasm, {level: 9}).length,
    final: Array.from(positions.slice(-4))}, null, 2));
