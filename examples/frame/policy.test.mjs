import test from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,rmSync,writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {openPolicy,parse,summarize} from './policy.mjs';

function trials() {
  return Array.from({length:5},(_,pid)=>({pid:pid+1,rows:[1,64,1024,4099,65536].map(n=>({
    n,hash:n,count:200,p:n===1?99:50,serial:100,frame:n===1?105:50
  }))}));
}

test('require both gates including exact boundary, separately per size',()=>{
  const runs=trials();
  for(const r of runs) r.rows[1].frame=51;
  runs[0].rows[2].frame=1000;
  assert.deepEqual(summarize(runs).map(r=>r.parallel),[false,false,true,true,true]);
  for(const r of runs.slice(0,3)) r.rows[0].frame=106;
  assert(!summarize(runs).some(r=>r.parallel));
});

test('reject duplicate processes, insufficient samples and changed outputs',()=>{
  const runs=trials();
  assert.throws(()=>summarize(runs.slice(1)));
  assert.throws(()=>summarize([...runs.slice(1),runs[1]]));
  runs[0].rows[1].hash++;
  assert.throws(()=>summarize(runs));
  runs[0].rows[1].hash--;
  runs[0].rows[1].count--;
  assert.throws(()=>summarize(runs));
  assert.throws(()=>parse('123\n1 45 50000\n10 20'));
});

test('missing evidence never selects a pool and respects SIMD tails',()=>{
  const dir=mkdtempSync(join(tmpdir(),'frame-'));
  try {
    writeFileSync(join(dir,'batch.h'),'#define FY_BATCH_LANES 4\n');
    const choose=openPolicy(dir);
    assert.equal(choose(1),'serial');
    assert.equal(choose(3),'serial');
    assert.equal(choose(65536),'simd');
    writeFileSync(join(dir,'batch.h'),'#define FY_BATCH_LANES 1\n');
    assert.equal(openPolicy(dir)(65536),'serial');
  } finally { rmSync(dir,{recursive:true,force:true}); }
});
