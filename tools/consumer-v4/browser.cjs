const {chromium}=require('playwright');
const {readFileSync:read,writeFileSync:write}=require('node:fs');
const {createHash}=require('node:crypto');
const {createServer}=require('node:http');
const {once}=require('node:events');
const assert=require('node:assert/strict');
const path=require('node:path');
async function main() {
  const root=process.env.BROWNIE;
  const metadata=read(path.join(root,'build.json'));
  const sha=bytes=>createHash('sha256').update(bytes).digest('hex');
  assert.equal(sha(metadata),process.env.BROWNIE_SHA256,'Brownie build.json pin');
  const sdk=JSON.parse(metadata);
  if(process.argv[2]==="--compare") {
    const native=JSON.parse(read(process.argv[3]));
    assert.equal(sdk.target,"wasm32-unknown-emscripten");
    assert.equal(sdk.brownie,native.sdk.version);
    assert.equal(sdk.engineVersion,sdk.brownie);
    assert.equal(sdk.nativeSHA256,native.sdk.librarySha256);
    assert.equal(sdk.fairyRevision,native.sdk.compilerRevision);
  }
  const files=new Map();
  for(const name of ['fairyc.wasm','fairyc.mjs','movement.mjs','worker.mjs','client.mjs','movement-worker.mjs','movement-client.mjs','deadline.mjs']) {
    const bytes=read(path.join(root,name));
    assert.equal(sha(bytes),sdk.sha256[name],name);
    files.set('/brownie/'+name,bytes);
  }
  for(const name of ['frame.mjs','worker.mjs','batch.mjs','kernel.mjs','kernel.wasm','renderer.mjs','scene.bin','scene.wgsl','game.mjs','scenario.mjs'])
    files.set('/'+name,read(name));
  const server=createServer((req,res)=>{
    if(req.url==='/')return res.end('<!doctype html><title>Fairy C frame</title><canvas width="64" height="64" style="width:512px;image-rendering:pixelated"></canvas>');
    if(!files.has(req.url))return res.writeHead(404).end();
    res.setHeader('Content-Type',req.url.endsWith('.wasm')?'application/wasm':req.url.endsWith('.mjs')?'text/javascript':'application/octet-stream');
    res.end(files.get(req.url));
  });
  server.listen(0,'127.0.0.1');
  await once(server,'listening');
  let browser;
  try {
    browser=await chromium.launch({channel:'chrome',headless:false,args:['--enable-unsafe-webgpu','--enable-features=Vulkan','--use-angle=vulkan','--enable-gpu']});
    const page=await browser.newPage();
    await page.goto('http://127.0.0.1:'+server.address().port);
    const {packet,...data}=await page.evaluate(async()=> (await import('/game.mjs')).play());
    await page.screenshot({path:'canvas.png'});
    write('committed.bin',Buffer.from(packet));
    console.log(JSON.stringify({chrome:browser.version(),brownie:sdk.brownie,nativeSHA256:sdk.nativeSHA256,revision:sdk.fairyRevision,
      metadata:sha(metadata),assets:Object.fromEntries(Array.from(files,([k,v])=>[k,sha(v)])),...data}));
  } finally {server.close();await browser?.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
