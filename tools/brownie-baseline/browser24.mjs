// Run only against a trusted, freshly built local web directory.
import assert from 'node:assert/strict';
import {readFileSync,writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {cpus} from 'node:os';
import {once} from 'node:events';
import {createRequire} from 'node:module';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
import {checkControl,controlDigest} from './review.mjs';
import {checkWeb,hash,read,web} from './pair.mjs';

const pairs=36;
const p95=values=>values.toSorted((a,b)=>a-b)[Math.ceil(values.length*0.95)-1];

export function summarize(samples) {
  assert.equal(samples.length,3*pairs);
  const rows=[1,100,1000].map(n=>{
    const group=samples.filter(s=>s.n===n);
    assert.equal(group.length,pairs);
    group.forEach((s,i)=>{
      assert.equal(s.groupedFirst,i%2===1);
      assert.ok(Number.isInteger(s.repeats) && s.repeats>0 && s.repeats===group[0].repeats);
      for(const v of [s.serial,s.grouped]) assert.ok(Number.isFinite(v) && v>0);
    });
    const serial=p95(group.map(s=>s.serial)),grouped=p95(group.map(s=>s.grouped));
    return {n,serial,grouped,ratio:grouped/serial};
  });
  return {rows,withinBudget:rows[0].ratio<=1.05 && rows[2].ratio<=0.85};
}

export function typedSummary(rounds,reverse=false) {
  assert.equal(rounds.length,5);
  const ratios=rounds.map(({control,candidate,candidateFirst},i)=>{
    assert.equal(candidateFirst,(i%2===1)!==reverse);
    for(const values of [control,candidate]) {
      assert.equal(values.length,100);
      for(const v of values) assert.ok(Number.isFinite(v) && v>=0);
      assert.ok(p95(values)>0);
    }
    return p95(candidate)/p95(control);
  });
  return {ratios,medianRatio:ratios.toSorted((a,b)=>a-b)[2],rounds};
}

function site(root,build,baseline,grants,control,aa) {
  const files=new Map([['/','<!doctype html><title>Fairy C verification</title>']]);
  const asset=name=>{
    const data=read(root,name);
    assert.equal(hash(data),build.sha256[name],name);
    return data;
  };
  for(const name of ['scalar.mjs','scalar.wasm','fairyc.mjs','fairyc.wasm','movement.mjs',
    'movement-client.mjs','movement-worker.mjs','deadline.mjs','worker.mjs','client.mjs','typed-cells.mjs'])
    files.set('/'+name,asset(name));
  for(const name of ['scalar-rows.mjs','browser-suite.mjs'])
    files.set('/'+name,readFileSync(new URL(name,import.meta.url)));
  files.set('/scalar-worker.mjs',`import {load} from './scalar.mjs';
    import {scalarRows} from './scalar-rows.mjs';
    self.onmessage=async e=>{
      try { postMessage(scalarRows(await load(),e.data)); }
      catch(error) { postMessage({error:String(error)}); }
    };`);
  const record=read(baseline,'build.json');
  assert.equal(hash(record),control.identity.files['web/build.json']);
  const pins=JSON.parse(record).sha256;
  const original=name=>{
    const data=read(baseline,name);
    assert.equal(hash(data),pins[name],name);
    return data;
  };
  const approvals={};
  for(const key of ['ledger','move_x_v1','damage_v1']) {
    const load=name=>JSON.parse(read(grants,key+'/'+name+'.json'));
    approvals[key]={source:original(key+'.brc').toString(),deployment:load('deployment'),
      policy:load('policy.draft').policy,run:load('run')};
  }
  const typedAssets={};
  for(const name of ['typed-client.mjs','typed-worker.mjs','worker-compat.mjs','typed-batch.mjs',
    'typed-cells.mjs','scalar.mjs','scalar.wasm','deadline.mjs']) {
    const before=original(name);
    const after=aa?before:files.get('/'+name)??before;
    files.set('/control/'+name,before);
    files.set('/candidate/'+name,after);
    typedAssets[name]={control:hash(before),candidate:hash(after)};
  }
  const server=createServer((req,res)=>{
    if(!files.has(req.url)) return res.writeHead(404).end();
    res.setHeader('Content-Type',req.url==='/'?'text/html':req.url.endsWith('.wasm')?'application/wasm':'text/javascript');
    res.setHeader('Cross-Origin-Opener-Policy','same-origin');
    res.setHeader('Cross-Origin-Embedder-Policy','require-corp');
    res.end(files.get(req.url));
  });
  return {server,typedAssets,approvals};
}

export async function main(root,pin,adapter,controlFile,baseline,grants,out,order) {
  const bytes=read(root,'web-build.json');
  assert.equal(hash(bytes),pin,'web build digest mismatch');
  const build=JSON.parse(bytes);
  assert.equal(build.schema,'fairyc.brownie-web/v1');
  const profile=read(root,'engine-profile.json');
  assert.equal(hash(profile),build.sha256['engine-profile.json']);
  const adapterHash=hash(readFileSync(adapter));
  checkWeb(build,JSON.parse(profile),adapterHash);
  const control=JSON.parse(readFileSync(controlFile));
  checkControl(control);
  const spec=read(baseline,'parity.json');
  assert.equal(hash(spec),control.identity.files['web/parity.json']);
  const require=createRequire(import.meta.url);
  const {chromium}=require('playwright');
  const {server,typedAssets,approvals}=site(root,build,baseline,grants,control,order==='aa');
  let browser,timer;
  try {
    server.listen(0,'127.0.0.1');
    await once(server,'listening');
    browser=await chromium.launch({channel:'chrome',headless:true});
    timer=setTimeout(()=>browser.close(),360000);
    const page=await browser.newPage();
    const errors=[];
    page.on('pageerror',e=>errors.push(String(e)));
    await page.goto('http://127.0.0.1:'+server.address().port);
    const isolated=await page.evaluate(()=>crossOriginIsolated);
    assert.equal(isolated,true);
    const metadata={measuredAt:new Date().toISOString(),browser:browser.version(),cpu:cpus()[0].model,playwright:require('playwright/package.json').version,
      platform:process.platform,arch:process.arch,isolated,controlDigest,build:pin,adapter:adapterHash,
      review:build.review,assets:build.sha256,typedAssets,grants:hash(JSON.stringify(approvals)),vectors:hash(spec),
      suite:hash(readFileSync(new URL('browser-suite.mjs',import.meta.url)))};
    if(order) {
      assert.ok(['ab','ba','aa'].includes(order));
      const cases={};
      for(const scenario of ['bytes1','stop1','bytes1000','same1000']){
        const rounds=[];
        for(let i=0;i<5;i++){
          const row={candidateFirst:(i%2===1)!==(order==='ba')};
          for(const side of row.candidateFirst?['candidate','control']:['control','candidate']){
            row[side]=await page.evaluate(async args=>(await import('./browser-suite.mjs')).typed(...args),
              [side,scenario,approvals]);
          }
          rounds.push(row);
        }
        cases[scenario]=rounds;
      }
      assert.deepEqual(errors,[]);
      writeFileSync(out,JSON.stringify({...metadata,schema:'fairyc.worker-control/v1',order,unit:'ms per tick',cases})+'\n',{flag:'wx'});
      return;
    }
    const rows=await page.evaluate(async spec=>(await import('./browser-suite.mjs')).parity(spec),JSON.parse(spec));
    assert.deepEqual(rows.page,control.rows);
    assert.deepEqual(rows.worker,control.rows);
    const lifecycle=await page.evaluate(async()=>(await import('./browser-suite.mjs')).lifecycle());
    assert.deepEqual(lifecycle.limits,{memoryBytes:web.memoryBytes,stackBytes:web.stackBytes});
    const modes={};
    for(const mode of ['direct','dual','single']) {
      const samples=await page.evaluate(async ([mode,pairs])=>
        (await import('./browser-suite.mjs')).measure(mode,pairs),[mode,pairs]);
      modes[mode]={...summarize(samples),samples};
      console.log(mode,modes[mode].rows);
    }
    const typed={};
    for(const scenario of ['alternate1','bytes100','bytes4096']) {
      const rounds=[];
      for(let i=0;i<5;i++) {
        const row={candidateFirst:i%2===1};
        for(const side of row.candidateFirst?['candidate','control']:['control','candidate']) {
          row[side]=await page.evaluate(async args=>(await import('./browser-suite.mjs')).typed(...args),
            [side,scenario,approvals]);
        }
        rounds.push(row);
      }
      typed[scenario]=typedSummary(rounds);
      console.log(scenario,typed[scenario].medianRatio);
    }
    assert.deepEqual(errors,[]);
    const report={...metadata,schema:'fairyc.browser-abi5/v1',emcc:build.version,
      engine:build.engine,rows,lifecycle,pairs,unit:'us per advance',modes,typedUnit:'ms per tick',typed};
    writeFileSync(out,JSON.stringify(report,null,2)+'\n',{flag:'wx'});
  } finally {
    clearTimeout(timer);
    server.close();
    await browser?.close();
  }
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  assert.equal(process.argv.length,9,'usage: browser24.mjs WEB TRUSTED_BUILD_SHA256 ADAPTER CONTROL CONTROL_WEB GRANTS NEW_REPORT');
  await main(...process.argv.slice(2));
}
