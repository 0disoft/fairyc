import {readFileSync} from "node:fs";
import {createHash} from "node:crypto";
import {verify} from "./build/site/verify.mjs";

const read = name => readFileSync(new URL("./build/site/" + name, import.meta.url));
const record = JSON.parse(read("build.json"));
if (record.schema !== "fairyc.browser-abi5-runtime/v1") throw Error("unexpected build record");
for (const file of ["abi5_runtime.c", "exports.c", "fairyc_exports.h", "fairyc.wasm", "fairyc.mjs"]) {
    if (createHash("sha256").update(read(file)).digest("hex") !== record.sha256[file])
        throw Error("artifact mismatch " + file);
}
const wasm = read("fairyc.wasm");
console.log(await verify("data:application/wasm;base64," + wasm.toString("base64")));
console.log(record);
