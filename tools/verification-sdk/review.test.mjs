import test from 'node:test';
import assert from 'node:assert/strict';
import {bindRelease} from './published.mjs';
import {checkLock,checkSubject} from './review.mjs';
import {hash} from '../brownie-baseline/pair.mjs';
import {decodeNative} from '../brownie-baseline/run.mjs';

const revision='a'.repeat(40),producer='b'.repeat(40);
const archives={'linux/x64':{sha256:'1'.repeat(64)},'win32/x64':{sha256:'2'.repeat(64)}};
const index={schema:'fairyc.published-release/v1',version:'v4.38.0',revision,archives};
const release={product:index.version,revision,platforms:{
  'linux/x64':{archive:archives['linux/x64'].sha256,compiler:'3'.repeat(64)},
  'win32/x64':{archive:archives['win32/x64'].sha256}
}};

test('publication requires both archives and the precise release tag commit',()=>{
  assert.equal(bindRelease(index,release,revision).sha256,release.platforms['linux/x64'].compiler);
  assert.throws(()=>bindRelease(index,release,producer),/tag mismatch/);
  assert.throws(()=>bindRelease(index,{...release,revision:producer},revision),/unpublished/);
  for(const platform of Object.keys(archives)) {
    const changed=structuredClone(release);
    changed.platforms[platform].archive='0'.repeat(64);
    assert.throws(()=>bindRelease(index,changed,revision));
  }
});

test('development binaries cannot be promoted by matching version and revision',()=>{
  const compiler=bindRelease(index,release,revision);
  const published={compiler,index};
  assert.equal(checkSubject({producer,compiler},index,published),'published');
  const dev={producer:revision,compiler:{...compiler,product:'4.38.0-dev'}};
  assert.equal(checkSubject(dev),'rehearsal');
  assert.throws(()=>checkSubject(dev,index,published),/compiler mismatch/);
  assert.throws(()=>checkSubject({producer,compiler},index),/transfer records/);
  assert.throws(()=>checkSubject({producer,compiler:{...compiler,sha256:'9'.repeat(64)}},index,published));
});

test('a new report digest cannot legitimize a changed source or extra native profile',()=>{
  const source={language:'fairyc-language/24'},host='0'.repeat(64);
  const check=lock=>{
    const bytes=Buffer.from(JSON.stringify(lock));
    checkLock(bytes,{locked:hash(bytes),host,source:{target:'x86_64-linux-gnu',
      migrated:{lock:hash(JSON.stringify(source,null,2)+'\n')}}});
  };
  const native={'x86_64-linux-gnu/host-release':host};
  check({...source,native});
  assert.throws(()=>check({...source,native:{...native,other:host}}));
  assert.throws(()=>check({native,language:'fairyc-language/21'}),/source lock/);
});

test('offline probe decoding rejects truncated, extra and inconsistent reports',()=>{
  const spec={vectors:[{id:'denied',profile:'p'}],profiles:{p:{output:'i32'}}};
  const raw=Buffer.alloc(232);
  raw.writeUInt32LE(3,104);
  raw.writeUInt32LE(4,112);
  raw.writeUInt32LE(1,116);
  assert.equal(decodeNative(raw,spec)[0].outcome,'denied');
  assert.throws(()=>decodeNative(raw.subarray(1),spec));
  assert.throws(()=>decodeNative(Buffer.concat([raw,raw]),spec));
  raw[120]=1;
  assert.throws(()=>decodeNative(raw,spec));
});
