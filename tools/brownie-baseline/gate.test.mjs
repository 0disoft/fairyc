import {test} from 'node:test';
import assert from 'node:assert/strict';
import {coverage,migrationGate} from './gate.mjs';
import {controlDigest} from './review.mjs';

const ids=Array.from({length:33},(_,i)=>String(i));
function sample(){
  const comparisons={},targets={};
  for(const key of ['reference','scalar','typed-worker','direct','worker']){
    const n=['direct','worker'].includes(key)?7:33;
    comparisons[key]={compared:n,unsupported_count:33-n,differences:[],first_business:null,
      first_strict:null,unsupported:ids.slice(n)};
    targets[key]={verified:ids.slice(0,n),unverified:[],unsupported:ids.slice(n)};
  }
  const sprite={overflow:{index:2,spent:14,unchanged:true}};
  return {version:'3.70.0',target_verification:targets,checks:{
    build_contract:{passed:true},sdk:{passed:true,passed_checks:58},parity:{passed:true,comparisons},
    chrome:{passed:true,snapshot_preflight:{cases:24},
      typed_replay:{reproduced:['hidden','short','wide','linked','linkedShort','linkedSuccess','sprite','overflow','bytes']},
      sprite_batch_v2:{typed:sprite,session:structuredClone(sprite)}}}};
}

test('an unsupported vector cannot be counted or silently replaced',()=>{
  assert.deepEqual(coverage(sample(),ids).counts.worker,{matched:7,unsupported:26});
  for(const mutate of [
    x=>x.checks.parity.comparisons.worker.compared++,
    x=>x.target_verification.direct.verified[1]='0',
    x=>x.checks.parity.comparisons.scalar.differences.push('fuel'),
    x=>x.checks.sdk.passed_checks--,
    x=>x.checks.chrome.snapshot_preflight.cases--,
    x=>x.checks.chrome.typed_replay.reproduced[0]='short',
    x=>x.checks.chrome.sprite_batch_v2.session.overflow.unchanged=false]){
    const x=sample();
    mutate(x);
    assert.throws(()=>coverage(x,ids));
  }
});

test('manual migration is a hold, not evidence for a later stage or a different kit',()=>{
  const kit={version:'current',platforms:{'linux/x64':{compiler:'candidate'}}};
  const report={compiler:'candidate',control:controlDigest,status:7,chain:{ready:false,compiler:'current',
    stages:[{plan:{from:1,to:2,ready:false,reason:'manual'}}]}};
  assert.equal(migrationGate(report,kit).ready,false);
  assert.throws(()=>migrationGate({...report,compiler:'previous'},kit));
  assert.throws(()=>migrationGate({...report,status:1},kit));
  report.chain.stages.push({plan:{from:2,to:3,ready:false}});
  assert.throws(()=>migrationGate(report,kit));
});

test('reviewed snapshot effects require exactly the two audited allocation paths', async()=>{
  const {checkTrace}=await import('./migrate24.mjs');
  const trace={language:'fairyc-language/24',accepted:true,diagnostics:[],
    functions:['duplicate','freeze_wide'].map(name=>({function:'$p1::source_snapshot::'+name,effects:['alloc','unknown']}))};
  checkTrace(trace);
  assert.throws(()=>checkTrace({...trace,accepted:false}));
  assert.throws(()=>checkTrace({...trace,language:'fairyc-language/23'}));
  assert.throws(()=>checkTrace({...trace,functions:trace.functions.slice(1)}));
  assert.throws(()=>checkTrace({...trace,functions:[...trace.functions,{function:'$p1::vm::execute',effects:['alloc']}]}));
});

test('review the two snapshot diagnostics without reading message text',async()=>{
  const {reviewedEffects}=await import('./gate.mjs');
  const diagnostics=['duplicate','freeze_wide'].map((name,i)=>{
    const fn='$p1::source_snapshot::'+name;
    return {code:'E7103',function:fn,path:[fn],effect:'alloc',
      sites:[{file:'src/source_snapshot.fy'},{role:i?'execution-drop':'execution-call'}]};
  });
  const review=ds=>reviewedEffects({ready:false,stages:[{},{},{reason:'translated',review:{status:'manual',diagnostics:ds}}]});
  review(diagnostics);
  assert.throws(()=>review(diagnostics.slice(1)));
  assert.throws(()=>review([...diagnostics,diagnostics[0]]));
  assert.throws(()=>review([diagnostics[0],{...diagnostics[1],effect:'wait'}]));
});
