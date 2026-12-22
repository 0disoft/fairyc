// Run in the output directory after the Dawn executable wrote native.rgba.
const {chromium} = require("playwright");
const {createHash} = require("node:crypto");
const {readFileSync} = require("node:fs");
const {createServer} = require("node:http");
const {join} = require("node:path");
const {once} = require("node:events");
const {strict: assert} = require("node:assert");

async function main() {
    const native = readFileSync("native.rgba");
    assert.equal(native.length, 64*64*4);
    const files = new Map([
        ["/scene.bin", readFileSync("scene.bin")],
        ["/scene.wgsl", readFileSync("scene.wgsl")],
        ["/renderer.mjs", readFileSync(join(__dirname,"renderer.mjs"))],
        ["/verify.mjs", readFileSync(join(__dirname,"verify.mjs"))]
    ]);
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
            args:["--enable-unsafe-webgpu","--enable-features=Vulkan","--use-angle=vulkan","--enable-gpu"]});
        const page = await browser.newPage();
        await page.goto("http://127.0.0.1:"+server.address().port);
        const result = await page.evaluate(async()=> (await import("/verify.mjs")).verify());
        assert.equal(result.digest, createHash("sha256").update(native).digest("hex"));
        console.log(JSON.stringify({chrome:browser.version(),...result}));
    } finally {
        server.close();
        if (browser) await browser.close();
    }
}
main().catch(error=>{console.error(error); process.exitCode=1;});
