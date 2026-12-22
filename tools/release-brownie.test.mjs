import test from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {mkdtempSync,writeFileSync,rmSync,renameSync} from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {linuxState,windows} from './release-support.mjs';
import {compare,checkControl,controlDigest} from './brownie-baseline/review.mjs';

const hash=x=>createHash('sha256').update(x).digest('hex');
const candidate={revision:'1'.repeat(40),sdk:{identity:'test'},platforms:{'linux/x64':{compiler:hash('candidate')}}};
const control={identity:{compiler:'2'.repeat(40),compilerSHA256:hash('old'),files:{native:hash('old library')}},
  rows:[{id:'overflow',value:null,error:6,offset:49,fuel_used:'4',committed:false}]};
const bytes=Buffer.from('candidate library');
const observation={schema:'fairyc.brownie-observation/v1',profile:'native',target:'x86_64-linux-gnu',
  control:controlDigest,revision:candidate.revision,compiler:candidate.platforms['linux/x64'].compiler,
  sdk:candidate.sdk,engine:hash('engine'),host:hash('host'),lock:hash('lock'),options:hash('options'),
  artifact:hash(bytes),rows:control.rows};

test('an observation cannot substitute for an authenticated control',()=>{
  assert.throws(()=>checkControl(control));
  const check=(changes,artifact=bytes)=>compare(candidate,control,'native',{...observation,...changes},artifact);
  check({});
  for(const field of ['profile','target','control','revision','compiler','sdk','lock','engine','host','options','artifact'])
    assert.throws(()=>check({[field]:undefined}),field);
  assert.throws(()=>check({revision:control.identity.compiler}));
  assert.throws(()=>check({compiler:control.identity.compilerSHA256}));
  assert.throws(()=>check({profile:'reference'}));
  assert.throws(()=>check({artifact:hash('old library')},Buffer.from('old library')));
  assert.throws(()=>check({},Buffer.from('changed')));
  assert.throws(()=>check({rows:[]}));
  for(const diff of [{offset:48},{error:0},{fuel_used:'5'},{committed:true},{value:'0'}])
    assert.throws(()=>check({rows:[{...control.rows[0],...diff}]}));
});

test('unfinished, failed, missing and mismatched platform runs remain distinct',t=>{
  const dir=mkdtempSync(join(tmpdir(),'fairyc-state-'));
  t.after(()=>rmSync(dir,{recursive:true,force:true}));
  const file=name=>join(dir,name);
  const status=()=>linuxState(name=>file(name.slice(6)),candidate.revision);
  assert.equal(status(),'not-run');
  writeFileSync(file('revision'),candidate.revision+'\n');
  assert.equal(status(),'in-progress');
  renameSync(file('revision'),file('failed'));
  assert.equal(status(),'failed');
  writeFileSync(file('passed'),candidate.revision+'\n');
  assert.throws(status,/conflicting/);
  rmSync(file('failed'));
  writeFileSync(file('linux.log'),JSON.stringify({schema:'fairyc.phase2-linux-evidence/v5',
    complete:true,passedCases:['case'],errors:[],missing:[],skipped:[]}));
  assert.equal(status(),'passed');
  writeFileSync(file('passed'),control.identity.compiler+'\n');
  assert.throws(status);
  assert.equal(windows({headSha:candidate.revision,workflowName:'Frontend',status:'in_progress',
    url:'https://github.com/0disoft/fairyc/actions/runs/123'},candidate.revision),'in-progress');
});
