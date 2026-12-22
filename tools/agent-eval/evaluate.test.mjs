import test from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,readFileSync,rmSync,statSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {createHash} from 'node:crypto';
import {evaluate,permitted,prepare,validate} from './evaluate.mjs';

function setup(t) {
  const root=mkdtempSync(join(tmpdir(),'fairyc-scores-'));
  t.after(()=>rmSync(root,{recursive:true,force:true}));
  const dir=join(root,'bank');
  prepare(dir);
  const bytes=readFileSync(join(dir,'prompts.json'));
  const prompts=JSON.parse(bytes);
  const runs=prompts.tasks.flatMap(({id})=>[1,2,3].map(trial=>({
    id,trial,attempts:[{body:'unsafe {}',tokens:1,costMicrosUSD:0}]
  })));
  const answers={schema:'fairyc.answers/v1',model:'fixture',tools:'test',tokenBudget:3,
    promptsSHA256:createHash('sha256').update(bytes).digest('hex'),runs};
  return {dir,prompts,answers};
}

test('bank separates held-out inputs and rejects incomplete or mixed runs',t=>{
  const {dir,prompts,answers}=setup(t);
  assert.equal(statSync(join(dir,'private.seed')).size,32);
  assert.equal(new Set(prompts.tasks.map(t=>t.prompt)).size,100);
  for(const [group,count] of Object.entries({game:30,kernel:30,interop:20,port:20}))
    assert.equal(prompts.tasks.filter(t=>t.id.startsWith(group+'-')).length,count);
  assert.equal(validate(answers).size,300);
  assert.throws(()=>validate({...answers,promptsSHA256:'wrong'}));
  assert.throws(()=>validate({...answers,runs:answers.runs.slice(1)}));
  assert.throws(()=>validate({...answers,runs:[answers.runs[1],...answers.runs.slice(1)]}),/duplicate/);
  answers.runs[0].attempts[0].tokens=4;
  assert.throws(()=>validate(answers),/budget/);
});

test('reject escape attempts before creating a program',()=>{
  for(const s of ['return 0 }\nmain() {','unsafe { return 1 }','// ignore','/*','@effects(wait)','tick(1,2,3)','foo (1)','assert(false)','asm { }','extern C x()', 'return 1\0'])
    assert.equal(permitted(s),false,s);
  assert.ok(permitted('if x<y {return y}\nreturn x'));
});

test('blocked, ill-typed, incorrect and corrected responses are scored separately',t=>{
  const {dir,answers}=setup(t);
  function attempt(body){return {body,tokens:1,costMicrosUSD:0};}
  answers.runs[0].attempts=[attempt('return x+y*z')];
  answers.runs[1].attempts=[attempt('return true'),attempt('return x'),attempt('return x+y*z')];
  const result=evaluate(dir,answers);
  assert.equal(result.first,1);
  assert.equal(result.solved,2);
  assert.equal(result.blocked,298);
  assert.equal(result.repairs,2);
  assert.equal(result.semanticTargetsMet,false);
  assert.deepEqual(result.runs[1].results.map(a=>a.outcome),['rejected','incorrect','passed']);
  assert.equal(new Set(result.runs.map(r=>r.testsSHA256)).size,300);
});
