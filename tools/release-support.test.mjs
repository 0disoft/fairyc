import test from 'node:test';
import assert from 'node:assert/strict';
import {windows,rollback,checkReleaseIdentity} from './release-support.mjs';

const revision='a'.repeat(40);
test('Windows native smoke alone is not a full run',()=>{
  const run={headSha:revision,workflowName:'Frontend',status:'completed',conclusion:'success',
    url:'https://github.com/0disoft/fairyc/actions/runs/123',jobs:[{name:'Windows native target smoke',conclusion:'success'}]};
  assert.throws(()=>windows(run,'b'.repeat(40)));
  assert.equal(windows(run,revision),'not-run');
  for(const name of ['Windows portable consumer','Go frontend (windows-latest)',
    ...Array.from({length:12},(_,i)=>'Windows Go CLI (shard '+i+')'),
    ...['lexer','parser-a-h','parser-i-r','parser-s-z'].map(g=>'Windows candidate proof ('+g+')')])
    run.jobs.push({name,conclusion:'success'});
  assert.equal(windows(run,revision),'passed');
  run.jobs.at(-1).conclusion='failure';
  assert.equal(windows(run,revision),'failed');
});

test('recovery requires the original SDK, bindings, binaries and firmware',()=>{
  const hash='d'.repeat(64);
  const before={commit:'c'.repeat(40),manifest:hash,version:'previous',binaries:{fairyc:hash},lanes:{}};
  for(const name of ['diagnostics','linuxPool','chrome','dawnReplay','poll','timer','sv39','longMode'])
    before.lanes[name]={status:'passed',evidence:{metadata:hash,assets:{'/scene.wgsl':hash},dawn:hash,firmware:hash}};
  const after=structuredClone(before);
  assert.equal(rollback(before,after,revision),'passed');
  assert.throws(()=>rollback(before,after,before.commit));
  const previous={...before,binaries:{fairyc:hash,probe:'a'.repeat(64)}};
  const restored={...after,binaries:{probe:previous.binaries.probe,fairyc:hash}};
  assert.equal(rollback(previous,restored,revision),'passed');
  restored.binaries.probe='b'.repeat(64);
  assert.equal(rollback(previous,restored,revision),'failed');
  delete restored.binaries.probe;
  assert.equal(rollback(previous,restored,revision),'failed');
  after.lanes.sv39.evidence.firmware='e'.repeat(64);
  assert.equal(rollback(before,after,revision),'failed');
  after.lanes.sv39.status='not-run';
  assert.equal(rollback(before,after,revision),'not-run');
});

test('development kit matches only its corresponding release, revision and SDK',()=>{
  const sdk={identity:'fairyc-sdk-stdlib/0',version:'2.0.0',language_revision:'fairyc-language/21',runtime_abi:'fairyc-runtime/0'};
  const kit={revision,product:'4.33.0-dev',sdk:{...sdk,consoleSDK:'2.2.0'}};
  const release={revision,product:'v4.33.0',sdk};
  checkReleaseIdentity(kit,release);
  checkReleaseIdentity({...kit,product:release.product},release);
  for(const product of ['v4.32.0','v4.33.1','v4.33.0-rc.1'])
    assert.throws(()=>checkReleaseIdentity(kit,{...release,product}));
  assert.throws(()=>checkReleaseIdentity(kit,{...release,revision:'b'.repeat(40)}));
  for(const key of Object.keys(sdk))
    assert.throws(()=>checkReleaseIdentity(kit,{...release,sdk:{...sdk,[key]:'different'}}));
});
