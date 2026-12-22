import test from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {mkdirSync,mkdtempSync,rmSync,writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {checkSDK,compare} from './loop.mjs';
import {scenario} from './scenario.mjs';

const sha=s=>createHash('sha256').update(s).digest('hex');
const sdk={version:'3.70.0',abiRevision:5,profile:'native',target:'x86_64-linux-gnu',
  librarySha256:sha('fixture'),compilerRevision:'fixture-revision'};

test('reject changed receipt, incompatible ABI, target, version and different library before launch',t=>{
  const dir=mkdtempSync(join(tmpdir(),'game-receipt-'));
  t.after(()=>rmSync(dir,{recursive:true,force:true}));
  mkdirSync(join(dir,'lib'));
  writeFileSync(join(dir,'lib/libbrownie.so.5'),'fixture');
  function save(fields) {
    const bytes=JSON.stringify({...sdk,...fields});
    writeFileSync(join(dir,'receipt.json'),bytes);
    return sha(bytes);
  }
  const pin=save({});
  assert.deepEqual(checkSDK(dir,pin,sdk.target).meta,sdk);
  assert.throws(()=>checkSDK(dir,pin,'x86_64-windows-msvc'));
  for(const change of [{version:'3.60.0'},{abiRevision:4},{librarySha256:sha('changed')}]) {
    const next=save(change);
    assert.throws(()=>checkSDK(dir,pin,sdk.target));
    assert.throws(()=>checkSDK(dir,next,sdk.target));
  }
});

test('compare both frames and failure details and reject correlated bad rollback',()=>{
  const shared={scenario:sha(JSON.stringify(scenario)),
    draws:[-1,-3].map(delta=>({delta,x:10+delta,rows:[0,10+delta,20,0,40,10],fuel:10,hash:sha(String(delta))})),
    rollback:{positions:[10,2147483647],fuel:9,row:1,error:6,offset:49,frame:[4,1,6],rows:[0,7,20,0,40,10]}};
  const native={...shared,sdk,schema:'fairyc.native-game/v1'};
  const web={...shared,brownie:sdk.version,nativeSHA256:sdk.librarySha256,revision:sdk.compilerRevision};
  assert.equal(compare(native,web).draws.length,2);
  for(const edit of [w=>w.draws[0].fuel++,w=>w.draws[1].hash=sha('wrong'),w=>w.rollback.row--,
    w=>w.rollback.offset++,w=>w.rollback.frame[1]--,w=>w.rollback.rows[1]++,w=>w.scenario=sha('other')]) {
    const changed=structuredClone(web);
    edit(changed);
    assert.throws(()=>compare(native,changed));
  }
  shared.rollback.positions[0]=7;
  assert.throws(()=>compare(native,web));
});
