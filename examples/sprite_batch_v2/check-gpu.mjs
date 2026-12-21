// Verify the independent record before the browser imports any generated code.
import {execFileSync} from "node:child_process";
import {copyFileSync, mkdtempSync, rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join, resolve} from "node:path";
import {fileURLToPath} from "node:url";
import {browserCheck} from "../../tools/web-release/browser.mjs";

const [trusted, build] = process.argv.slice(2);
if (!trusted || !build) throw Error("usage: node check-gpu.mjs TRUSTED_BINDINGS BUILD_DIRECTORY");
const local = path => fileURLToPath(new URL(path, import.meta.url));
function verify(directory) {
    execFileSync(process.execPath, [local("../../tools/verify-browser.mjs"), resolve(trusted), directory],
        {stdio:["ignore","ignore","inherit"]});
}
verify(resolve(build));
const site = mkdtempSync(join(tmpdir(), "fairyc-sprites-"));
try {
    for (const file of ["fairyc.mjs","fairyc.wasm","build.json","bindings.json","fairyc.d.ts","fairyc.d.mts"])
        copyFileSync(join(build, file), join(site, file));
    verify(site);
    for (const file of ["fixture.json","positions.mjs","verify-gpu.mjs"])
        copyFileSync(local(file), join(site, file));
    for (const file of ["renderer.mjs","sprite.wgsl"])
        copyFileSync(local("../webgpu_move_x/" + file), join(site, file));
    const report = await browserCheck(site, "sprite_batch_v2", "chromium");
    console.log(JSON.stringify(report));
    if (report.status !== "passed") process.exitCode = 2;
} finally {
    rmSync(site, {recursive:true, force:true});
}
