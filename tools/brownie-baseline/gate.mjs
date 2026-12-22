// Local rehearsal. Only trusted, freshly built kits and pinned controls.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {kitIdentity} from '../consumer-v4/decision.mjs';
import {brownieReview,controlDigest} from './review.mjs';
import {verifyTree,checkTrace,migrated} from './migrate24.mjs';
import {scalar} from './run.mjs';
import {verifyPair} from "./candidate.mjs";
import {pair} from "./pair.mjs";

const hash=x=>createHash('sha256').update(x).digest('hex');
const read=(dir,file)=>readFileSync(join(dir,file));
const json=(dir,file)=>JSON.parse(read(dir,file));
const replay=['hidden','short','wide','linked','linkedShort','linkedSuccess','sprite','overflow','bytes'];
export function coverage(bundle,ids,paired=false) {
  assert.equal(bundle.version,'3.70.0');
  assert.equal(ids.length,33);
  assert.equal(new Set(ids).size,33);
  const {checks,target_verification:targets}=bundle;
  for(const key of [paired?'pair_contract':'build_contract','sdk','chrome','parity']) assert.equal(checks[key].passed,true,key);
  assert.equal(checks.sdk.passed_checks,58);
  const chrome=checks.chrome;
  assert.equal(chrome.snapshot_preflight.cases,24);
  assert.deepEqual(chrome.typed_replay.reproduced.toSorted(),replay.toSorted());
  assert.deepEqual(chrome.sprite_batch_v2.typed,chrome.sprite_batch_v2.session);
  assert.deepEqual(chrome.sprite_batch_v2.typed.overflow,{index:2,spent:14,unchanged:true});
  const counts={};
  for(const name of ['reference','scalar','typed-worker','direct','worker']) {
    const summary=checks.parity.comparisons[name], target=targets[name];
    const n=['direct','worker'].includes(name)?7:33;
    assert.equal(summary.compared,n,name);
    assert.deepEqual(summary.differences,[]);
    assert.equal(summary.first_business,null);
    assert.equal(summary.first_strict,null);
    assert.equal(summary.unsupported_count,33-n);
    assert.deepEqual(summary.unsupported.toSorted(),ids.slice(n).toSorted());
    assert.deepEqual(target.verified.toSorted(),ids.slice(0,n).toSorted());
    assert.deepEqual(target.unsupported.toSorted(),summary.unsupported.toSorted());
    assert.deepEqual(target.unverified,[]);
    counts[name]={matched:n,unsupported:summary.unsupported_count};
  }
  return {sdk:58,snapshots:24,replays:replay.length,counts};
}

export function migrationGate(report,kit) {
  assert.equal(report.control,controlDigest);
  assert.equal(report.compiler,kit.platforms['linux/x64'].compiler);
  assert.equal(report.chain.compiler,kit.version);
  const {stages,ready}=report.chain;
  assert.ok([1,3,7].includes(report.status));
  assert.ok(stages.length>=1 && stages.length<=3);
  for(const [i,{plan}] of stages.entries()) {
    assert.equal(plan.from,i+1);
    assert.equal(plan.to,i+2);
    if(i<stages.length-1) assert.equal(plan.ready,true);
  }
  assert.equal(ready,stages.length===3 && stages.at(-1).plan.ready);
  assert.equal(ready,report.status===1);
  return {ready,stages:stages.map(({plan:{from,to,ready,reason},review})=>({from,to,ready,reason,review}))};
}

export function reviewedEffects(migration) {
  assert.equal(migration.stages.length,3);
  const review=migration.stages[2].review;
  assert.equal(review.status,'manual');
  assert.equal(migration.ready,false);
  const expected=new Map([
    ['$p1::source_snapshot::duplicate','execution-call'],
    ['$p1::source_snapshot::freeze_wide','execution-drop']
  ]);
  for(const d of review.diagnostics) {
    assert.equal(d.code,'E7103');
    assert.equal(d.effect,'alloc');
    assert.equal(d.path[0],d.function);
    assert.equal(d.sites[0].file,'src/source_snapshot.fy');
    assert.equal(d.sites[1].role,expected.get(d.function));
    assert.ok(expected.delete(d.function));
  }
  assert.equal(expected.size,0);
}

export async function gate(root,paired) {
  const kitDir=join(root,'pkg/kit'),kit=kitIdentity(kitDir);
  const adapter=hash(read(kitDir,'bin/fairyc-brownie'));
  assert.ok(read(kitDir,'SHA256SUMS').toString().split('\n').includes(adapter+'  ./bin/fairyc-brownie'));
  const native=brownieReview(kit,join(root,'brownie'));
  const {identity,rows}=json(root,'brownie/control.json');
  const migration=migrationGate(json(root,'migration.json'),kit);
  const engine24=json(root,'brownie/native.json').build.language===24;
  if(engine24) {
    verifyTree(join(root,'engine24'),migrated.engine,migrated.lock);
    checkTrace(json(root,'effects24.json'));
    reviewedEffects(migration);
  }
  for(const name of ['native','reference']) {
    const receipt=json(root,'brownie/'+name+'.json');
    const obj='objects/'+name+'/';
    assert.deepEqual(receipt.build,json(root,obj+'fc5.json'));
    assert.equal(receipt.build.adapter,adapter);
    assert.equal(receipt.build.header,hash(read(root,obj+"fc5.h")));
    assert.equal(receipt.host,hash(read(root,"linked/src/tools/abi5/host.c")));
    assert.equal(receipt.runtime,hash(read(root,"linked/runtime.c")));
    assert.equal(receipt.build.object,hash(read(root,obj+'fc5.o')));
    assert.equal(receipt.artifact,hash(read(root,'linked/'+name+'/libbrownie.so.5')));
    assert.equal(receipt.build.language,engine24?24:identity.language);
    assert.equal(receipt.engine,engine24?migrated.engine:identity.engine);
    assert.equal(receipt.lock,engine24?migrated.lock:identity.files['engine/fairy.lock']);
    assert.equal(receipt.build.engine,receipt.engine);
    assert.equal(receipt.build.lock,receipt.lock);
    if(engine24) {
      assert.equal(receipt.build.sdk,migrated.sdk);
      assert.equal(receipt.lanes,hash(read(root,'linked/src/tools/abi5/lanes.h')));
    }
  }
  const bundle=json(root,paired?'pair.json':'candidate/bundle.json'), web=json(root,'web/web-build.json');
  assert.equal(web.adapter,adapter);
  if(paired) {
    assert.ok(engine24);
    assert.equal(bundle.schema,"fairyc.brownie-pair-run/v1");
    assert.equal(web.review,pair.web24);
    const actual=verifyPair(root);
    for(const key of Object.keys(actual)) assert.deepEqual(bundle[key],actual[key]);
    for(const name of ["chrome","parity","sdk","consumers"]) assert.equal(hash(read(root,name+".log")),bundle.checks[name].log_sha256);
  } else {
    assert.equal(web.review,hash(read(kitDir,"share/brownie/web370.json")));
    assert.equal(web.engine,identity.engine);
    assert.equal(web.lock,identity.files["engine/fairy.lock"]);
  }
  assert.equal(bundle.web_build,hash(read(root,'candidate/web/build.json')));
  assert.equal(bundle.files['web/web-build.json'].sha256,hash(read(root,'web/web-build.json')));
  for(const name of ['native','reference']) {
    const lib=name+'/lib/libbrownie.so.5';
    assert.equal(bundle.files[lib].sha256,paired?native.observations[name].artifact:identity.files[lib]);
  }
  for(const name of ['scalar.wasm','scalar.mjs','fairyc.wasm','fairyc.mjs']) assert.ok(web.sha256[name]);
  for(const [name,sum] of Object.entries(web.sha256)) {
    assert.match(name,/^[\w-]+\.[a-z0-9]+$/);
    assert.equal(hash(read(root,'web/'+name)),sum,name);
    assert.equal(bundle.files['web/'+name].sha256,sum,name);
  }
  const pinned=name=>{
    const data=read(root,'candidate/web/'+name);
    assert.equal(hash(data),paired && name!=="parity.json"?web.sha256[name]:identity.files['web/'+name]);
    return data;
  };
  assert.deepEqual(await scalar(pinned('scalar.mjs'),pinned('scalar.wasm'),JSON.parse(pinned('parity.json'))),rows);
  const suite=coverage(bundle,rows.map(x=>x.id),paired);
  assert.equal(read(root,'stream.log').toString().trim(),'native=available reference=unsupported');
  const frame=read(root,'frames.log').toString().trim();
  assert.equal(frame,'PASS sprite_batch_v2: deltas, Chrome cells and overflow rollback '+bundle.checks.chrome.sprite_batch_v2.typed.frameHexLE);
  const obs=read(root,'interrupt.log').toString().split('\n');
  for(const name of ['abi5_deadline','abi5_tick_interrupt','abi5_tick','priority']) assert.ok(obs.includes('PASS '+name));
  if(paired) {
    assert.deepEqual(bundle.target_verification.native.verified.toSorted(),rows.map(x=>x.id).sort());
    return {schema:"fairyc.brownie-paired-gate/v1",revision:kit.revision,adapter,controlDigest,decision:"hold",
      blockers:["independent review","release qualification"],migration,engine:migrated,
      suite,events:6150,frames:"matched including overflow rollback",interruptPriority:"matched",
      receipts:bundle.receipts,wasm:web.sha256["fairyc.wasm"],scalar:web.sha256["scalar.wasm"],report:hash(read(root,"pair.json"))};
  }
  return {schema:'fairyc.brownie-p0/v1',revision:kit.revision,adapter,controlDigest,
    decision:'hold',blockers:[...(engine24?['web engine still language 21']:migration.ready?[]:['language migration']), 'independent review','native control used by Brownie suite'],
    migration,reviewedNative:engine24?migrated:null,candidate:{native:native.observations.native,reference:native.observations.reference,
      vectorsPerNativeProfile:rows.length,scalarControlReplay:rows.length,referenceStream:'unsupported',interruptPriority:'matched'},
    controlSuite:suite,frames:{cells:'matched',overflowRollback:'matched',wasm:hash(read(root,'sprite/build/checked/fairyc.wasm'))}};
}
if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  const paired=process.argv[3]==="--paired24";
  assert.equal(process.argv.length,paired?4:3);
  try {console.log(JSON.stringify(await gate(resolve(process.argv[2]),paired),null,2));}
  catch(error) {console.error(JSON.stringify({decision:'stop',reason:error.message}));process.exitCode=1;}
}
