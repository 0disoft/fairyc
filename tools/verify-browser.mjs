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
if (record.schema === "fairyc.browser-bindings/v1") {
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
console.log("Verified "+manifest+" and "+files.join(", "));
