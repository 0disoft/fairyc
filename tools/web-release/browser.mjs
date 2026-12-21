import {createServer} from "node:http";
import {once} from "node:events";
import {existsSync,readFileSync} from "node:fs";
import {createRequire} from "node:module";
import {join} from "node:path";
import {hardware,passed,skipped} from "./evidence.mjs";

const require = createRequire(import.meta.url);
export function playwrightVersion() {
    try { return require("playwright/package.json").version; }
    catch { return null; }
}

const files = ["fairyc.mjs","fairyc.wasm","build.json","worker.mjs","client.mjs",
    "movement.mjs","verify.mjs","verify-movement.mjs","verify-worker.mjs",
    "verify-batch.mjs","verify-gpu.mjs","fixture.json","positions.mjs","renderer.mjs","sprite.wgsl"];

function serve(site) {
    return createServer((req,res)=>{
        if (req.url==="/") {
            res.setHeader("Content-Type","text/html");
            return res.end("<!doctype html><canvas width=64 height=64></canvas>");
        }
        if (req.url==="/scalar-worker.mjs") {
            res.setHeader("Content-Type","text/javascript");
            return res.end(`import {loadChecked} from "./fairyc.mjs";
                const api=await loadChecked(); postMessage(api.fairy_add(10,-3));`);
        }
        const file=req.url.slice(1);
        if (!files.includes(file) || !existsSync(join(site,file))) {
            res.writeHead(404).end();
            return;
        }
        res.setHeader("Content-Type",file.endsWith(".wasm")?"application/wasm":
            file.endsWith(".mjs")?"text/javascript":"text/plain");
        res.end(readFileSync(join(site,file)));
    });
}

async function runPage(page,profile) {
    if (profile==="brownie") return page.evaluate(async()=>{
        const {move,trap,recovery}=await (await import("./verify-worker.mjs")).verifyWorker();
        return {move:[move.x,move.fuel_used],trap:[trap.x,trap.error,trap.offset,trap.fuel_used],recovery};
    });
    if (profile==="scalar") return page.evaluate(()=>new Promise((resolve,reject)=>{
        const worker=new Worker("./scalar-worker.mjs",{type:"module"});
        worker.onerror=()=>reject(Error("worker failed"));
        worker.onmessage=e=>resolve({add:e.data});
    }));
    const adapter=await page.evaluateHandle(async()=>await navigator.gpu?.requestAdapter());
    const info=await adapter.evaluate(a=>{
        if (!a?.info) return null;
        const {vendor,architecture,device,description,isFallbackAdapter}=a.info;
        return {vendor,architecture,device,description,isFallbackAdapter};
    });
    if (!hardware(info)) return null;
    if (profile==="sprite_batch_v2") return page.evaluate(async ({adapter,info})=>{
        const {verifySprites}=await import("./verify-gpu.mjs");
        return {adapter:info,...await verifySprites(document.querySelector("canvas"),adapter)};
    },{adapter,info});
    return page.evaluate(async ({adapter,info})=>{
        const {draws,pixelsChecked}=await (await import("./verify.mjs")).verify(document.querySelector("canvas"),adapter);
        return {adapter:info,draws,pixelsChecked};
    },{adapter,info});
}

export async function browserCheck(site,profile,engine) {
    if (!playwrightVersion()) return skipped("playwright-unavailable");
    const launcher=require("playwright")[engine];
    const chrome=engine==="chromium" && process.env.WEB_CHROME==="1";
    if (!chrome && !existsSync(launcher.executablePath())) return skipped("browser-unavailable");
    const gpu=(profile==="projection" || profile==="sprite_batch_v2") && process.env.WEB_VULKAN==="1";
    const browser=await launcher.launch({headless:true,channel:chrome?"chrome":undefined,
        args:gpu?["--enable-unsafe-webgpu","--enable-features=Vulkan","--use-angle=vulkan","--enable-gpu"]:[]});
    const server=serve(site);
    let timer;
    try {
        server.listen(0,"127.0.0.1");
        await once(server,"listening");
        const page=await browser.newPage();
        await page.goto("http://127.0.0.1:"+server.address().port);
        const result=await Promise.race([runPage(page,profile),new Promise((_,reject)=>{
            timer=setTimeout(()=>reject(Error("browser deadline")),90000);
        })]);
        return result ? passed({...result,version:browser.version()}) : skipped("hardware-adapter-unavailable");
    } finally {
        clearTimeout(timer);
        server.close();
        server.closeAllConnections();
        await browser.close();
    }
}
