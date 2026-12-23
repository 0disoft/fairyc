import test from 'node:test';
import assert from 'node:assert/strict';
import {summarize,typedSummary} from './browser24.mjs';
import {scalarRows} from './scalar-rows.mjs';

const samples=()=>[1,100,1000].flatMap(n=>Array.from({length:36},(_,i)=>({
  n,repeats:1,serial:100,grouped:i===0?500:n===1?105:85,groupedFirst:i%2===1
})));

test('nearest-rank p95 requires both movement thresholds',()=>{
  const rows=samples();
  assert.equal(summarize(rows).withinBudget,true);
  rows[1].grouped=106;
  assert.equal(summarize(rows).withinBudget,false);
  rows[1].grouped=105;
  rows.at(-1).grouped=86;
  assert.equal(summarize(rows).withinBudget,false);
});

test('incomplete, biased or invalid movement pairs cannot pass',()=>{
  assert.throws(()=>summarize(samples().slice(1)));
  for(const change of [{n:10},{groupedFirst:true},{repeats:2},{serial:0},{grouped:NaN}]) {
    const rows=samples();
    Object.assign(rows[0],change);
    assert.throws(()=>summarize(rows));
  }
});

test('typed medians retain paired round order and sample counts',()=>{
  const rounds=[1,2,4,5,3].map((v,i)=>({candidateFirst:i%2===1,
    control:Array(100).fill(v),candidate:Array(100).fill(v*v)}));
  const result=typedSummary(rounds);
  assert.deepEqual(result.ratios,[1,2,4,5,3]);
  assert.equal(result.medianRatio,3);
  rounds[0].candidate.pop();
  assert.throws(()=>typedSummary(rounds));
});

test('a stale plan must fail for the expected reason in each JS realm',()=>{
  const spec={profiles:{p:{params:[]}},vectors:[{profile:'p'},{profile:'p'}]};
  for(const stale of [()=>{},()=>{throw Error('other');}]) {
    let generation=0;
    const vm={prepare:()=>({status:0,generation:++generation}),tick:p=>{
      if(p.generation!==generation) stale();
      return {generation,value:1,fuel_used:5,outcome:'return'};
    }};
    assert.throws(()=>scalarRows(vm,spec),/expected stale plan rejection/);
  }
});
