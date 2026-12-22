const {chromium}=require('playwright');
const {readFileSync:read,writeFileSync:write,mkdirSync}=require('node:fs');
const {createServer}=require('node:http');
const {once}=require('node:events');
const {createHash}=require('node:crypto');
const {join}=require('node:path');
const assert=require('node:assert/strict');
async function main(){
    const {distribution}=await import('./report.mjs');
    const [site,out,mode]=process.argv.slice(2);
    assert(['pilot','full'].includes(mode));
    const frames=mode==='full'?10000:240,warmup=60;
    const assets=['scene.mjs','scene.bin','scene.wgsl','renderer.mjs'];
    for(const fn of ['move_row','transform','cull3']) for(const file of ['kernel.wasm','kernel.mjs','batch.mjs'])
        assets.push(fn+'/'+file);
    const files=new Map(assets.map(name=>['/'+name,read(join(site,name))]));
    const server=createServer((req,res)=>{
        res.setHeader('Cross-Origin-Opener-Policy','same-origin');
        res.setHeader('Cross-Origin-Embedder-Policy','require-corp');
        if(req.url==='/')return res.end('<!doctype html><style>body{margin:0}canvas{display:block}</style><canvas></canvas>');
        if(!files.has(req.url))return res.writeHead(404).end();
        res.setHeader('Content-Type',req.url.endsWith('.wasm')?'application/wasm':req.url.endsWith('.mjs')?'text/javascript':'application/octet-stream');
        res.end(files.get(req.url));
    });
    mkdirSync(out);
    const compiler=createHash("sha256").update(read(process.env.FAIRYC)).digest("hex");
    const meta={mode,compiler,frames,warmup,device:read('/sys/class/drm/card1/device/device','utf8').trim(),
        assets:Object.fromEntries([...files].map(([k,v])=>[k,createHash('sha256').update(v).digest('hex')]))};
    assert.equal(meta.device,'0x46a3');
    write(join(out,'plan.json'),JSON.stringify(meta,null,2));
    server.listen(0,'127.0.0.1');
    await once(server,'listening');
    try {
        for(let trial=1;trial<=(mode==='full'?5:1);trial++) {
            const browser=await chromium.launch({channel:'chrome',headless:true,
                args:['--enable-unsafe-webgpu','--enable-features=Vulkan','--use-angle=vulkan','--enable-gpu']});
            try {
                const page=await browser.newPage({viewport:{width:1920,height:1080}});
                await page.goto('http://127.0.0.1:'+server.address().port);
                const result=await page.evaluate(async params=>(await import('/scene.mjs')).measure(...params),[frames,warmup]);
                result.chrome=browser.version();
                result.trial=trial;
                result.plan=createHash("sha256").update(JSON.stringify(meta)).digest("hex");
                write(join(out,trial+'.json'),JSON.stringify(result));
                const interval=distribution(result.samples.map(s=>s[3]));
                console.log(trial,result.timer,result.resources,interval.p99,interval.over);
            } finally {await browser.close();}
        }
    } finally {server.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
