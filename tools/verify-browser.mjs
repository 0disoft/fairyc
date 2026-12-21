// Verify a local deployment before serving it. Do not execute any site code.
import {createHash} from "node:crypto";
import {readFileSync,realpathSync,statSync} from "node:fs";
import {join,relative,isAbsolute,sep} from "node:path";

const [trusted,site,...extra] = process.argv.slice(2);
if (!trusted || !site || extra.length)
    throw Error("usage: node tools/verify-browser.mjs TRUSTED_RECORD SITE_DIRECTORY");
const root = realpathSync(site);
const rel = relative(root,realpathSync(trusted));
if (!(isAbsolute(rel) || rel.startsWith(".."+sep)))
    throw Error("keep the trusted record outside the deployment");
const bytes = readFileSync(trusted);
const record = JSON.parse(bytes);
const files = ["fairyc.mjs","fairyc.wasm"];
let manifest;
if (record.schema === "fairyc.browser-bindings/v1" || record.schema === "fairyc.browser-bindings/v2") {
    const batch = record.schema === "fairyc.browser-bindings/v2";
    if ((record.profile === "frames-v2") !== batch || (record.loader === "frames-v2") !== batch)
        throw Error("binding profile mismatch");
    manifest = "bindings.json";
    files.push("fairyc.d.ts","fairyc.d.mts","build.json");
} else if (record.mode === "archive" || record.mode === "source") {
    manifest = "build.json";
    files.push("worker.mjs","client.mjs","movement.mjs");
} else throw Error("expected browser bindings or a reviewed Brownie build record");
if (record.target !== "wasm32-unknown-emscripten") throw Error("unexpected target");
const local = join(root,manifest);
const a = statSync(local), b = statSync(trusted);
if (a.dev === b.dev && a.ino === b.ino) throw Error("record must be an independent copy");
if (!bytes.equals(readFileSync(local))) throw Error("record mismatch: "+manifest);
for (const file of files) {
    const actual = createHash("sha256").update(readFileSync(join(root,file))).digest("hex");
    if (actual !== record.sha256?.[file]) throw Error("digest mismatch: "+file);
}
if (record.schema === "fairyc.browser-bindings/v2") {
    const build = JSON.parse(readFileSync(join(root,"build.json")));
    if (build.schema !== "fairyc.browser-frames/v2" || build.target !== record.target ||
        build.memoryBytes !== 16777216 || build.maximumMemoryBytes !== 33554432 ||
        build.stackBytes !== 1048576 || !Array.isArray(record.functions) ||
        JSON.stringify(build.exports) !== JSON.stringify(record.functions.map(fn => fn.symbol)) ||
        ["fairyc.wasm","fairyc.mjs"].some(file => build.sha256?.[file] !== record.sha256[file]))
        throw Error("inconsistent frames-v2 build record");
}
console.log("Verified "+manifest+" and "+files.join(", "));
