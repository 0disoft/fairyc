// Run in the output directory after the Dawn executable wrote native.rgba.
const {chromium} = require("playwright");
const {createHash} = require("node:crypto");
const {readFileSync} = require("node:fs");
const {createServer} = require("node:http");
const {join} = require("node:path");
const {once} = require("node:events");
const {strict: assert} = require("node:assert");

async function main() {
    const v2 = process.argv[2] === "--v2";
    const independent = process.argv[2] === "--independent";
    const native = independent ? null : readFileSync("native.rgba");
    if (!independent) assert.equal(native.length, 64*64*4);
    const files = new Map([
        ["/scene.bin", readFileSync("scene.bin")],
        ["/scene.wgsl", readFileSync("scene.wgsl")],
        ["/renderer.mjs", readFileSync(join(__dirname,"renderer.mjs"))],
        ["/verify.mjs", readFileSync(join(__dirname,v2?"verify2.mjs":"verify.mjs"))]
    ]);
    const sizes=["hd","full","odd"];
    if(v2) for(const name of sizes) files.set("/"+name+".bin",readFileSync(name+".bin"));
    const server = createServer((req,res)=>{
        if (req.url === "/") return res.end('<!doctype html><link rel="icon" href="data:,">');
        if (!files.has(req.url)) return res.writeHead(404).end();
        res.setHeader("Content-Type",req.url.endsWith(".mjs")?"text/javascript":"application/octet-stream");
        res.end(files.get(req.url));
    });
    server.listen(0,"127.0.0.1");
    await once(server,"listening");
    let browser;
    try {
        browser = await chromium.launch({channel:"chrome",headless:true,
            args:process.platform==="win32" ? ["--enable-unsafe-webgpu","--enable-gpu"] : ["--enable-unsafe-webgpu","--enable-features=Vulkan","--use-angle=vulkan","--enable-gpu"]});
        const page = await browser.newPage();
        await page.goto("http://127.0.0.1:"+server.address().port);
        if (independent && !await page.evaluate(async()=>!!await navigator.gpu?.requestAdapter())) {
            console.log(JSON.stringify({chrome:browser.version(),unavailable:true}));
            return;
        }
        const result = await page.evaluate(async()=> (await import("/verify.mjs")).verify());
        assert.equal(result.digest, independent ? "f8cdc9e02e2c5f2b3333b13f3d1a43cfa71cdf2e32e86d18b19ebc19a2c6d8d4" : createHash("sha256").update(native).digest("hex"));
        if(v2) for(const name of sizes) assert.equal(result.hashes[name],createHash("sha256").update(readFileSync(name+"/native.rgba")).digest("hex"));
        console.log(JSON.stringify({chrome:browser.version(),...result}));
    } finally {
        server.close();
        if (browser) await browser.close();
    }
}
main().catch(error=>{console.error(error); process.exitCode=1;});
