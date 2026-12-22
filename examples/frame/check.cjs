const {chromium} = require('playwright');
const {createServer} = require('node:http');
const {readFile} = require('node:fs/promises');
const {once} = require('node:events');

async function check() {
  const server = createServer(async (req,res) => {
    if (req.url === '/') return res.end('<!doctype html>');
    if (!/^\/wasm32-unknown-emscripten-(aos|soa)-w[1248]\/\w+\.(wasm|mjs)$/.test(req.url))
      return res.writeHead(404).end();
    res.setHeader('Content-Type',req.url.endsWith('.wasm')?'application/wasm':'text/javascript');
    try { res.end(await readFile('.'+req.url)); } catch { res.writeHead(404).end(); }
  });
  server.listen(0,'127.0.0.1');
  await once(server,'listening');
  let browser;
  try {
    browser = await chromium.launch({channel:'chrome', headless:true});
    console.log(browser.version());
    const page = await browser.newPage();
    await page.goto('http://127.0.0.1:'+server.address().port);
    for (const layout of ['aos','soa']) for (const width of [1,2,4,8]) {
      console.log(layout,width,await page.evaluate(async ({layout,width}) => {
        const {createFrame} = await import('./wasm32-unknown-emscripten-'+layout+'-w'+width+'/frame.mjs');
        const Real = Worker;
        let stale = false, delay = true;
        // Delay real replies only. Exercise the generation guard once.
        window.Worker = class extends Real {
          set onmessage(fn) {
            super.onmessage = fn && (e => {
              if (stale) e.data.generation--;
              if (delay) setTimeout(()=>fn(e), Math.random()*20); else fn(e);
            });
          }
        };
        const f = createFrame();
        function assert(ok) { if (!ok) throw new Error('frame assertion'); }
        const n=4099, a=new Int32Array(2*n), bytes=new Uint8Array(a.buffer);
        const x=i=>layout==='soa'?i:2*i, v=i=>layout==='soa'?n+i:2*i+1;
        function init() {
          for (let i=0;i<n;i++) { a[x(i)]=i; a[v(i)]=i%19; }
        }
        function hash() {
          const out=new Uint32Array(f.read().buffer);
          let h=2166136261;
          for (let i=0;i<n;i++) {
            assert(out[x(i)]===0);
            h=Math.imul(h^out[v(i)],16777619);
          }
          return (h>>>0).toString(16);
        }
        async function run(code,opts) {
          const result=await f.run(n,bytes,{timeoutMs:15000,...opts});
          if (result.code!==code) throw new Error(JSON.stringify(result));
          assert(hash()==='e5b71fe4');
          return result;
        }
        try {
          assert((await f.run(1,new Uint8Array(8),{timeoutMs:15000})).code===0);
          for (let k=0;k<5;k++) {
            init();
            const p=run(0);
            a.fill(-1);
            await p;
          }
          init();
          a[v(n-1)]=-1;
          a[x(3)]=2147483647;
          assert((await run(5)).row===3);
          a[v(3)]=-1;
          const r=await run(4);
          assert(r.row===3 && r.reason===6);
          a.fill(0);
          const c=new AbortController();
          const p=run(6,{signal:c.signal});
          c.abort();
          await p;
          await run(7,{timeoutMs:1});
          stale=true;
          await run(1);
          stale=false;
          init();
          await run(0);
          delay=false;
          const {timings}=await run(0,{profile:true});
          assert(timings.length===width && timings.reduce((s,t)=>s+t.count,0)===n);
          for (const t of timings) for (const key of ['packMs','postMs','roundTripMs','runMs','unpackMs'])
            assert(Number.isFinite(t[key]) && t[key]>=0);
          assert(!('timings' in await run(0)));
          const closing=f.run(n,bytes);
          f.close();
          assert((await closing).code===6 && !f.read().length);
          return JSON.stringify({hash:'e5b71fe4',timings});
        } finally { f.close(); window.Worker=Real; }
      },{layout,width}));
    }
  } finally { await browser?.close(); server.close(); }
}
check().catch(err=>{console.error(err);process.exitCode=1;});
