import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {spawnSync} from 'node:child_process';
import {mkdirSync, mkdtempSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {test} from 'node:test';
import {decide, kitIdentity, review} from './consumer-v4/decision.mjs';

const sha = s => createHash('sha256').update(s).digest('hex');
const json = o => JSON.stringify(o,null,2)+'\n';
const revision = 'c'.repeat(40);

function fixture(t) {
  const root=mkdtempSync(join(tmpdir(),'fairyc-consumer-'));
  t.after(()=>rmSync(root,{force:true,recursive:true}));
  const kit=join(root,'kit'),dir=join(root,'evidence');
  mkdirSync(join(kit,'bin'),{recursive:true});
  mkdirSync(join(dir,'external'),{recursive:true});
  mkdirSync(join(dir,'local'));
  const version=['Fairy C Stage 0','product: 4.10.0-dev','compiler: (devel)',
    'sdk: fairyc-sdk-stdlib/0 2.0.0','language: fairyc-language/21',
    'default console: fairyc-language/23 (SDK 2.2.0)','runtime: fairyc-runtime/0',
    'revision: '+revision,'modified: false',''].join('\n');
  const files={REVISION:revision+'\n',IDENTITY:version,'bin/fairyc':'compiler','bin/fairyc-lsp':'lsp','bin/probe':'probe'};
  let sums='';
  for(const [name,data] of Object.entries(files)) {
    writeFileSync(join(kit,name),data);
    sums+=sha(data)+'  ./'+name+'\n';
  }
  writeFileSync(join(kit,'SHA256SUMS'),sums);
  const c=kitIdentity(kit);
  const lanes={};
  for(const name of ['diagnostics','linuxPool','chrome','dawnReplay','poll','timer','sv39','longMode',
    'physicalBoard','independentOperator','agent','windows']) lanes[name]={status:'not-run',reason:'fixture'};
  const local={schema:'fairyc.consumer/v1',commit:revision,version,manifest:sha(sums),decision:'experimental',
    host:{platform:'linux',arch:'x64',cpu:'test',node:'test',release:'test'},binaries:{fairyc:sha('compiler'),'fairyc-lsp':sha('lsp'),probe:sha('probe')},lanes};
  const save=()=>writeFileSync(join(dir,'local/report.json'),json(local));
  save();
  function add(lane='physicalBoard',status='passed',log='test trace') {
    const folder=join(dir,'external',lane);
    mkdirSync(folder);
    const device=json({device:'rig one',platform:'linux/x64'});
    writeFileSync(join(folder,'device.json'),device);
    writeFileSync(join(folder,'run.log'),log);
    writeFileSync(join(folder,'input.bin'),'scene');
    const receipt={schema:'fairyc.observation/v1',lane,status,platform:'linux/x64',
      revision,product:c.product,sdk:c.sdk,binaries:c.platforms['linux/x64'],candidateSHA256:sha(json(c)),
      deviceSHA256:sha(device),inputSHA256:sha('scene'),logSHA256:sha(log)};
    const put=(data=json(receipt))=>writeFileSync(join(folder,'receipt.json'),data);
    put();
    return {folder,receipt,put};
  }
  return {kit,c,dir,local,save,add,read:()=>review(c,dir)};
}

test('separate local and external lanes, with no automatic promotion',t=>{
  const {read,add}=fixture(t);
  add();
  add('agent','failed','second trace');
  add('independentOperator','unsupported','third trace');
  const draft=read();
  const result=decide(draft,sha(json(draft)));
  assert.equal(result.schema,'fairyc.decision/v1');
  assert.equal(result.decision,'experimental');
  assert.deepEqual(result.externalCounts,{passed:1,failed:1,unsupported:1,'not-run':1});
  assert.equal(result.external.windows.status,'not-run');
  assert.ok(!('physicalBoard' in result.local.lanes));
});

test('reject mixed revision, version, SDK, device, input, compiler, lane, raw trace and duplicate keys',t=>{
  const {read,add}=fixture(t);
  const {receipt,put}=add();
  for(const field of Object.keys(receipt)) {
    const invalid={...receipt,[field]:'wrong'};
    put(json(invalid));
    assert.throws(read,undefined,field);
    delete invalid[field];
    put(json(invalid));
    assert.throws(read,undefined,'missing '+field);
  }
  put(json(receipt).replace('{','{"status":"failed",'));
  assert.throws(read,/canonical/);
  put();
  add('agent');
  assert.throws(read,/reused raw log/);
});

test('withdrawn, replaced or consistently rehashed evidence no longer matches approval',t=>{
  const {read,add,dir}=fixture(t);
  const {folder,receipt,put}=add();
  const pin=sha(json(read()));
  writeFileSync(join(folder,'run.log'),'replacement');
  assert.throws(read);
  put(json({...receipt,logSHA256:sha('replacement')}));
  assert.throws(()=>decide(read(),pin),/digest mismatch/);
  rmSync(join(folder,'input.bin'));
  assert.throws(read);
  rmSync(folder,{recursive:true});
  assert.throws(()=>decide(read(),pin),/digest mismatch/);
  mkdirSync(join(dir,'external','physicalBoard-copy'));
  assert.throws(read,/unknown external lane/);
});

test('local kit cannot qualify Windows or inject external passes',t=>{
  const {kit,read,add,local,save}=fixture(t);
  local.lanes.windows={status:'passed'};
  save();
  assert.throws(read);
  local.lanes.windows={status:'not-run',reason:'Linux'};
  save();
  add('windows');
  assert.throws(read,/win32/);
  writeFileSync(join(kit,'bin/fairyc'),'replaced');
  assert.throws(()=>kitIdentity(kit),/bin\/fairyc/);
});

test('CLI pins the exact draft and never outputs partial results on rejection',t=>{
  const {dir,kit,add}=fixture(t);
  const {folder}=add();
  const run=(...args)=>spawnSync(process.execPath,['tools/consumer-v4/decision.mjs','--kit',kit,dir,...args],
    {cwd:join(import.meta.dirname,'..'),encoding:'utf8'});
  const observation=spawnSync(process.execPath,["tools/consumer-v4/decision.mjs","--kit",kit,folder,"--observe","physicalBoard","linux/x64","passed"],
    {cwd:join(import.meta.dirname,".."),encoding:"utf8"});
  assert.equal(observation.status,0,observation.stderr);
  writeFileSync(join(folder,"receipt.json"),observation.stdout);
  const draft=run('--draft');
  assert.equal(draft.status,0,draft.stderr);
  const pin=sha(draft.stdout);
  const verified=run('--verify',pin);
  assert.equal(verified.status,0,verified.stderr);
  assert.equal(JSON.parse(verified.stdout).reviewSHA256,pin);
  writeFileSync(join(folder,'device.json'),json({platform:'linux/x64',device:'rig two'}));
  const bad=run('--verify',pin);
  assert.notEqual(bad.status,0);
  assert.equal(bad.stdout,'');
});

test('local evidence must match every original output it claims',t=>{
  const {local,save,read}=fixture(t);
  local.lanes.diagnostics={status:'passed',elapsedMs:1,evidence:Array(8).fill({})};
  save();
  assert.throws(read,/diagnostics.jsonl/);
  delete local.lanes.diagnostics;
  save();
  assert.throws(read);
});

test('Windows development kits have their own subject without a Linux probe',t=>{
  const {kit,dir,local}=fixture(t);
  rmSync(join(kit,'bin'),{recursive:true});
  mkdirSync(join(kit,'bin'));
  const files={REVISION:revision+'\n',IDENTITY:local.version,'bin/fairyc.exe':'win-compiler','bin/fairyc-lsp.exe':'win-lsp'};
  let sums='';
  for(const [path,data] of Object.entries(files)) {
    writeFileSync(join(kit,path),data);
    sums+=sha(data)+'  ./'+path+'\n';
  }
  writeFileSync(join(kit,'SHA256SUMS'),sums);
  const subject=kitIdentity(kit);
  assert.deepEqual(subject.platforms,{'win32/x64':{compiler:sha('win-compiler'),lsp:sha('win-lsp')}});
  assert.throws(()=>review(subject,dir));
  rmSync(join(dir,'local'),{recursive:true});
  const draft=review(subject,dir);
  assert.equal(draft.local,null);
  assert.equal(draft.external.windows.status,'not-run');
  writeFileSync(join(kit,'bin/fairyc-lsp.exe'),'modified');
  assert.throws(()=>kitIdentity(kit));
});
