import test from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {mkdirSync,mkdtempSync,rmSync,symlinkSync,unlinkSync,writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {authenticate,inventory} from './verify.mjs';

function kit(t) {
  const root=mkdtempSync(join(tmpdir(),'verification-kit-'));
  t.after(()=>rmSync(root,{recursive:true,force:true}));
  mkdirSync(join(root,'bin'));
  writeFileSync(join(root,'bin/fairyc'),'compiler');
  writeFileSync(join(root,'control.json'),'control');
  const data=JSON.stringify({schema:'fairyc.verification-sdk/v1',files:inventory(root)});
  writeFileSync(join(root,'manifest.json'),data);
  return {root,pin:createHash('sha256').update(data).digest('hex')};
}

test('pin precedes any compiler or helper execution',t=>{
  const {root,pin}=kit(t);
  assert.equal(authenticate(root,pin).files.length,2);
  assert.throws(()=>authenticate(root,'0'.repeat(64)),/untrusted manifest/);
  writeFileSync(join(root,'manifest.json'),'invalid json');
  assert.throws(()=>authenticate(root,pin),/untrusted manifest/);
});

test('mixed compiler, missing control and extra executable are rejected',t=>{
  const {root,pin}=kit(t);
  const reject=()=>assert.throws(()=>authenticate(root,pin),/SDK contents changed/);
  writeFileSync(join(root,'bin/fairyc'),'other');
  reject();
  writeFileSync(join(root,'bin/fairyc'),'compiler');
  writeFileSync(join(root,'bin/fairyc-brownie'),'extra');
  reject();
  unlinkSync(join(root,'bin/fairyc-brownie'));
  unlinkSync(join(root,'control.json'));
  reject();
});

test('a link cannot substitute for an identical pinned file',t=>{
  const {root,pin}=kit(t);
  const other=kit(t);
  unlinkSync(join(root,'control.json'));
  symlinkSync(join(other.root,'control.json'),join(root,'control.json'));
  assert.throws(()=>authenticate(root,pin),/control.json/);
});
