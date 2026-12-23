import assert from 'node:assert/strict';
import {test} from 'node:test';
import {p95} from './phase-pairs.mjs';

test('phase diagnostics use the 95th observation of each independent column',()=>{
  const rows=Array.from({length:100},(_,i)=>[100-i,i+1,0,i*100].join(' ')).join('\n');
  assert.deepEqual(p95(rows,4),[95,95,0,9400]);
  assert.throws(()=>p95(rows,3));
  assert.throws(()=>p95(rows.split('\n').slice(1).join('\n'),4));
  assert.throws(()=>p95(rows.replace('100 ','-1 '),4));
});
