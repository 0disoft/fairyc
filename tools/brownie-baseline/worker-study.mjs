// Only for a reviewed local adapter and trusted builds. Never changes engine policy.
import assert from 'node:assert/strict';
import {mkdirSync,readFileSync,writeFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {checkWebReceipt,hash,loaderPin} from './pair.mjs';
import {checkControl,controlDigest} from './review.mjs';
import {main,summarize,typedSummary} from './browser24.mjs';

const orders=['ab','ba','aa','ab','ab','aa','ba','ab','aa','ab','ba','aa','ab'];
const cases=['bytes1','stop1','bytes1000','same1000'];
const median=values=>{
  const a=values.toSorted((a,b)=>a-b);
  return (a[Math.floor((a.length-1)/2)]+a[Math.floor(a.length/2)])/2;
};

export function decision(ab,aa,identical=false) {
  assert.equal(ab.length,9);
  assert.equal(aa.length,4);
  assert.ok([...ab,...aa].every(x=>Number.isFinite(x)&&x>0));
  const groups=[0,3,6].map(i=>median(ab.slice(i,i+3)));
  const outside=aa.filter(x=>x<0.95||x>1.05).length;
  const hits=groups.filter(x=>x>1.05).length;
  const forward=median(ab.filter((_,i)=>i%3!==1));
  const reverse=median(ab.filter((_,i)=>i%3===1));
  const status=outside?'inconclusive-control':(forward>1.05)!==(reverse>1.05)?'inconclusive-order':
    hits>=2?(identical?'inconclusive-identical':'regression-signal'):'no-repeated-signal';
  return {status,median:median(ab),forward,reverse,groups,hits,outside,ab,aa};
}

export function movement(runs){
  assert.equal(runs.length,3);
  const results=runs.map(summarize);
  return {results,qualified:results.every(r=>r.withinBudget)};
}

export function analyze(dir) {
  const load=file=>JSON.parse(readFileSync(join(dir,file+'.json')));
  const runs=[1,2,3].map(i=>load('movement-'+i));
  const controls=orders.map((order,i)=>{
    const run=load('control-'+(i+1));
    assert.equal(run.order,order);
    assert.equal(run.schema,'fairyc.worker-control/v1');
    assert.equal(run.unit,'ms per tick');
    return run;
  });
  const first=runs[0];
  const control=load('control');
  const build=readFileSync(join(dir,'web-build.json'));
  assert.equal(hash(build),first.build);
  const receipt=JSON.parse(build);
  assert.equal(receipt.schema,'fairyc.brownie-web/v1');
  assert.deepEqual(receipt.sha256,first.assets);
  assert.equal(receipt.review,first.review);
  checkWebReceipt(receipt,first.adapter);
  checkControl(control);
  assert.equal(first.controlDigest,controlDigest);
  assert.equal(first.review,loaderPin);

  assert.equal(first.vectors,control.identity.files['web/parity.json']);
  assert.deepEqual(first.rows.page,control.rows);
  // SHA-256 of sorted [filename, SHA-256] pairs from the pinned control web/build.json.
  const pins=Object.keys(first.typedAssets).sort().map(name=>[name,first.typedAssets[name].control]);
  assert.equal(hash(JSON.stringify(pins)),'b83f976a214cf7e42b6da4678df141655493e60c8c598c2580774316b058cbd2','control assets');
  const identicalTypedAssets=pins.every(([name,digest])=>(receipt.sha256[name]??digest)===digest);
  assert.equal(new Set([...runs,...controls].map(r=>r.measuredAt)).size,16,'repeated run');
  for(const r of [...runs,...controls]){
    for(const k of ['browser','review','cpu','platform','arch','playwright','build','adapter','assets','suite','vectors','grants','controlDigest']){
      assert.ok(first[k],k);
      assert.deepEqual(r[k],first[k],k);
    }
    assert.ok(Number.isFinite(Date.parse(r.measuredAt)));
    assert.equal(r.isolated,true);
    assert.deepEqual(Object.keys(r.typedAssets),Object.keys(first.typedAssets));
    for(const [name,v] of Object.entries(r.typedAssets)){
      const expected=first.typedAssets[name];
      assert.equal(v.control,expected.control);
      assert.equal(v.candidate,r.order==='aa'?v.control:(receipt.sha256[name]??v.control));
    }
  }
  for(const r of runs){
    assert.equal(r.schema,'fairyc.browser-abi5/v1');
    assert.equal(r.order,undefined);
    assert.equal(r.unit,'us per advance');
    assert.equal(r.pairs,36);
    assert.equal(r.engine,receipt.engine);
    assert.equal(r.emcc,receipt.version);
    assert.equal(r.typedUnit,'ms per tick');
    for(const name of ['alternate1','bytes100','bytes4096'])
      assert.deepEqual(r.typed[name],typedSummary(r.typed[name].rounds));
    for(const name of ['direct','dual','single']){
      const {samples,...recorded}=r.modes[name];
      assert.deepEqual(recorded,summarize(samples));
    }
    assert.equal(r.lifecycle.ok.outcome,'return');
    assert.equal(r.lifecycle.ok.error,0);
    assert.equal(r.lifecycle.fail.outcome,'trap');
    assert.equal(r.rows.page.length,33);
    assert.deepEqual(r.rows.page,r.rows.worker);
    assert.deepEqual(r.rows,first.rows);
    assert.deepEqual(r.lifecycle.limits,{memoryBytes:16<<20,stackBytes:4<<20});
    assert.equal(r.lifecycle.ok.x,7);
    assert.equal(r.lifecycle.ok.fuel_used,5);
    assert.equal(r.lifecycle.fail.x,2147483647);
    assert.equal(r.lifecycle.fail.offset,49);
    assert.equal(r.lifecycle.fail.fuel_used,4);
    assert.equal(r.lifecycle.fail.error,6);
  }
  const modes=Object.fromEntries(['direct','dual','single'].map(mode=>[mode,movement(runs.map(r=>r.modes[mode].samples))]));
  const g08={};
  for(const key of cases){
    const ab=[],aa=[];
    for(const r of controls){
      const rounds=r.cases[key];
      const result=typedSummary(rounds,r.order==="ba");
      (r.order==='aa'?aa:ab).push(result.medianRatio);
    }
    g08[key]=decision(ab,aa,identicalTypedAssets);
  }
  const eligible=Object.entries(modes).filter(([,m])=>m.qualified).map(([name])=>name);
  return {schema:'fairyc.worker-study/v1',browser:first.browser,cpu:first.cpu,build:first.build,
    functional:'passed',independentAcceptance:'unverified',modes,g08,
    identicalTypedAssets,
    recommendation:{default:'serial',eligible,scope:'independent contiguous same-plan rows with sufficient worst-case fuel only',
      policyChanged:false,manualApprovalRequired:true}};
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)){
  const args=process.argv.slice(2);
  if(args.length===2&&args[0]==='--summarize'){
    console.log(JSON.stringify(analyze(args[1]),null,2));
  }else{
    assert.equal(args.length,7,'usage: worker-study.mjs WEB TRUSTED_BUILD_SHA256 ADAPTER CONTROL CONTROL_WEB GRANTS NEW_DIR');
    const dir=args.pop();
    const build=readFileSync(join(args[0],'web-build.json'));
    assert.equal(hash(build),args[1]);
    assert.equal(JSON.parse(build).review,loaderPin);
    const control=readFileSync(args[3]);
    checkControl(JSON.parse(control));
    mkdirSync(dir);
    writeFileSync(join(dir,'control.json'),control,{flag:'wx'});
    writeFileSync(join(dir,'web-build.json'),build,{flag:'wx'});
    for(let i=1;i<=3;i++) await main(...args,join(dir,'movement-'+i+'.json'));
    for(const [i,order] of orders.entries()){
      console.log('G08',i+1,order);
      await main(...args,join(dir,'control-'+(i+1)+'.json'),order);
    }
    writeFileSync(join(dir,'summary.json'),JSON.stringify(analyze(dir),null,2)+'\n',{flag:'wx'});
  }
}
