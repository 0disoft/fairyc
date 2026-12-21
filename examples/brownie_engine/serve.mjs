// Run in the generated site. Never serve the native host or compiler sources.
import {createServer} from "node:http";
import {readFile} from "node:fs/promises";

const types = new Map([
    ["/fairyc.wasm","application/wasm"], ["/build.json","application/json"],
    ...["fairyc","worker","client","verify","verify-worker","verify-batch","benchmark","movement","verify-movement"].map(name=>["/"+name+".mjs","text/javascript"])
]);
createServer(async ({url}, res) => {
    res.setHeader("Cache-Control","no-store");
    if (url === "/") {
        res.writeHead(200,{"Content-Type":"text/html; charset=utf-8"});
        return res.end(`<!doctype html><title>Fairy C Worker verification</title>
<h1>Brownie move_x · Worker verification</h1><pre>Running…</pre>
<script type="module">
const out=document.querySelector("pre");
try {
    const {verifyWorker}=await import("./verify-worker.mjs");
    out.textContent="Passed\\n"+JSON.stringify(await verifyWorker(), null, 2);
} catch (error) { out.textContent="Failed: "+error.message; }
</script>`);
    }
    if (!types.has(url)) return res.writeHead(404).end();
    try {
        const bytes=await readFile(new URL("."+url,import.meta.url));
        res.writeHead(200,{"Content-Type":types.get(url)}).end(bytes);
    } catch { res.writeHead(404).end(); }
}).listen(8080,"127.0.0.1",()=>console.log("http://127.0.0.1:8080/"));
