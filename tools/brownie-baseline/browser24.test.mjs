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

import {decision,movement} from './worker-study.mjs';

test('each of three fresh movement runs must clear both thresholds',()=>{
  const runs=[samples(),samples(),samples()];
  assert.equal(movement(runs).qualified,true);
  runs[2][1].grouped=106;
  assert.equal(movement(runs).qualified,false);
  assert.throws(()=>movement(runs.slice(1)));
});

test('control noise and order dependence suspend G08 decisions',()=>{
  const group=Array(9).fill(1.06),control=Array(4).fill(1);
  assert.equal(decision(group,control).status,'regression-signal');
  assert.equal(decision(group,[1,1,1,0.94]).status,'inconclusive-control');
  assert.equal(decision(group,control,true).status,'inconclusive-identical');
  assert.equal(decision(group,[1,1,1,0.94],true).status,'inconclusive-control');
  const skew=group.map((v,i)=>i%3===1?1:v);
  assert.equal(decision(skew,control).status,'inconclusive-order');
  assert.throws(()=>decision(group.slice(1),control));
  assert.throws(()=>decision(group,[1,1,1,NaN]));
  const reversed=Array.from({length:5},(_,i)=>({candidateFirst:i%2===0,control:Array(100).fill(1),candidate:Array(100).fill(2)}));
  assert.equal(typedSummary(reversed,true).medianRatio,2);
  assert.throws(()=>typedSummary(reversed));
});
