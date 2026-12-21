// Verify a checked Frames v2 distribution before running its loader in Workers.
import assert from "node:assert/strict";
import {execFileSync} from "node:child_process";
import {once} from "node:events";
import {readFileSync} from "node:fs";
import {createServer} from "node:http";
import {createRequire} from "node:module";
import {join} from "node:path";
import {fileURLToPath} from "node:url";

const [trusted, site] = process.argv.slice(2);
if (!trusted || !site) throw Error("usage: node check-worker.mjs TRUSTED_BINDINGS BUILD_DIRECTORY");
const local = path => fileURLToPath(new URL(path, import.meta.url));
execFileSync(process.execPath, [local("../../tools/verify-browser.mjs"), trusted, site]);
const {chromium, firefox} = createRequire(import.meta.url)("playwright");
const fixture = JSON.parse(readFileSync(local("fixture.json"), "utf8"));

async function worker({initial, delta, expected}) {
    const {loadChecked} = await import("./fairyc.mjs");
    const s = await loadChecked();
    const snapshot = frame => Array.from(frame.copyTo(new Int32Array(initial.length * 4)));
    const first = s.init(Int32Array.from(initial.flat()));
    const moved = s.tickBatch(Int32Array.from(delta.flat()), first);
    const before = snapshot(moved);
    const pages = s.grow(1);
    const positions = Int32Array.from(expected.flatMap(row => row.slice(0, 2)));
    const applied = s.applyPositions(positions, moved);
    const after = snapshot(applied);
    positions[2] = 2147483647;
    const limit = s.applyPositions(positions, applied);
    positions[2] = expected[1][0];
    let trapped = false;
    try {
        s.tickBatch(Int32Array.of(-3, 0, 1, 1), limit);
    } catch (error) {
        if (!(error instanceof WebAssembly.RuntimeError)) throw error;
        trapped = true;
    }
    const recovered = s.frame();
    postMessage({before, after, pages, trapped, epoch: recovered.epoch,
        restored: snapshot(recovered), stale: s.applyPositions(positions, limit),
        resumed: snapshot(s.applyPositions(positions, recovered)), closed: s.shutdown()});
}
const routes = new Map([
    ["/", ["text/html", "<!doctype html>"]],
    ["/worker.mjs", ["text/javascript", `await (${worker})(${JSON.stringify(fixture)})`]],
    ["/fairyc.mjs", ["text/javascript", readFileSync(join(site, "fairyc.mjs"))]],
    ["/fairyc.wasm", ["application/wasm", readFileSync(join(site, "fairyc.wasm"))]],
]);
const server = createServer((req, res) => {
    const route = routes.get(req.url);
    if (!route) return res.writeHead(404).end();
    res.writeHead(200, {"Content-Type": route[0]}).end(route[1]);
});
server.listen(0, "127.0.0.1");
await once(server, "listening");
try {
    for (const engine of [chromium, firefox]) {
        const browser = await engine.launch(engine === chromium && process.env.WEB_CHROME === "1"
            ? {channel: "chrome"} : {});
        try {
            const page = await browser.newPage();
            await page.goto("http://127.0.0.1:" + server.address().port);
            const result = await page.evaluate(() => new Promise((resolve, reject) => {
                const w = new Worker("/worker.mjs", {type: "module"});
                const timer = setTimeout(() => finish(reject, Error("worker timeout")), 15000);
                function finish(fn, value) {
                    clearTimeout(timer);
                    w.terminate();
                    fn(value);
                }
                w.onerror = event => finish(reject, Error(event.message));
                w.onmessage = event => finish(resolve, event.data);
            }));
            const expected = fixture.expected.flat();
            assert.deepEqual(result, {before: expected, after: expected, pages: 256,
                trapped: true, epoch: 2, restored: [7,20,8,8,2147483647,11,6,6], stale: false,
                resumed: expected, closed: true});
            assert.equal(Buffer.from(Int32Array.from(result.before).buffer).toString("hex"), fixture.frameHexLE);
            console.log(engine.name(), browser.version(), "Frames v2 Worker passed");
        } finally {
            await browser.close();
        }
    }
} finally {
    server.close();
}
