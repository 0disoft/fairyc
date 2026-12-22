// Offline evaluator. No inference, network, native builds or model-supplied commands.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {createHash,randomBytes} from 'node:crypto';
import {mkdirSync,mkdtempSync,readFileSync,rmSync,writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {bank} from './bank.mjs';

const hash=data=>createHash('sha256').update(data).digest('hex');
const json=o=>JSON.stringify(o,null,2)+'\n';
const tasks=Object.entries(bank).flatMap(([group,rows])=>rows.map(([prompt,body,oracle],i)=>({
  id:group+'-'+String(i+1).padStart(2,'0'),group,prompt,oracle,
  body:body.includes('return ')?body:'return '+body,profile:group==='kernel'?'kernel.irq':'frame.update'
})));
const signature='export tick(x: i32, y: i32, z: i32) -> i32';
const prompts=json({schema:'fairyc.tasks/v1',language:'fairyc-language/24',signature,
  instruction:'Return the function body only. Inputs x,y are 0..255 inclusive and z is 1..255. Use local integer operations and control flow only. No comments, calls, directives, imports or unsafe operations.',
  tasks:tasks.map(({id,prompt,profile})=>({id,profile,prompt}))});

export function prepare(dir) {
  mkdirSync(dir,{mode:0o700});
  writeFileSync(join(dir,'prompts.json'),prompts);
  writeFileSync(join(dir,'private.seed'),randomBytes(32),{mode:0o600});
}

// Only an integer body may enter the fixed function. Reject scope escapes,
// comments, attributes, recursion and calls before invoking the compiler.
export function permitted(body) {
  if(typeof body!=='string'||!body.trim()||body.length>4096||
     /[^A-Za-z0-9_ \r\n\t{}()=!<>&|+*/%:~^\-]/.test(body)||
     /\/[*\/]|\*\/|\b(unsafe|asm|extern|use|export|resource|move|edit|parallel|spawn|tick|test|assert|drop|defer|ptr|as|fn)\b/.test(body)) return false;
  for(const match of body.matchAll(/([A-Za-z_]\w*)\s*\(/g))
    if(!['if','for','return'].includes(match[1])) return false;
  let depth=0;
  for(const ch of body) {
    if(ch==='{') depth++;
    if(ch==='}' && --depth<0) return false;
  }
  return depth===0;
}

function cases(task,seed,trial) {
  const tuples=[[0,0,1],[255,255,255],[255,0,1],[0,255,255],[1,2,3],[2,1,2],
    [128,127,128],[127,128,1],[0,1,2],[1,0,1],[7,7,7],[16,15,16],[1,255,2],
    [193,194,245],[194,224,240],[223,240,255],[224,245,64],[240,1,8],[244,2,8],[245,0,1]];
  const salt=seed.toString('hex')+':'+task.id+':'+trial;
  for(let i=0;i<20;i++) {
    const [x,y,z]=Buffer.from(hash(salt+':'+i),'hex');
    tuples.push([x,y,1+z%255]);
  }
  const checks=tuples.map(a=>{
    const want=task.oracle(...a);
    assert.ok(Number.isSafeInteger(want) && Math.abs(want)<2147483648);
    return '    assert(app.tick('+a.join(', ')+') == '+want+')';
  });
  return 'use main as app\n@test\nprobe() {\n'+checks.join('\n')+'\n}\n';
}

function check(fc,cwd,task,body,tests) {
  if(!permitted(body)) return 'blocked';
  writeFileSync(join(cwd,'fairy.toml'),'schema = "fairyc.manifest/v1"\n[package]\nuid = "eval.probe"\nname = "probe"\nversion = "1.0.0"\nlanguage = "fairyc-language/24"\nsource = "src"\n[execution]\n"main::tick" = "'+task.profile+'"\n');
  writeFileSync(join(cwd,'src/main.fy'),signature+' {\n'+body+'\n}\n');
  writeFileSync(join(cwd,'tests/hidden.fy'),tests);
  function run(args) {
    const p=spawnSync(fc,args,{cwd,encoding:'utf8',timeout:10000,maxBuffer:1<<20});
    if(p.error || p.signal) throw p.error??Error(p.signal);
    return p;
  }
  const checked=run(['check','--json']);
  if(checked.status===3 && JSON.parse(checked.stdout).status==='failed') return 'rejected';
  assert.equal(checked.status,0,checked.stderr);
  const effect=run(['effects','--json','--trace']);
  assert.equal(effect.status,0,effect.stderr);
  const report=JSON.parse(effect.stdout);
  assert.ok(report.accepted && report.functions.some(f=>f.profile===task.profile && f.function.endsWith('::tick')));
  const result=run(['test','--json']);
  assert.ok(result.status===0 || result.status===5,result.stderr);
  const r=JSON.parse(result.stdout);
  assert.equal(r.engine,'interpreter');
  assert.equal(r.count,1);
  assert.equal(r.tests[0].identity,'tests::hidden::probe');
  if(result.status===0 && r.status==='ok' && r.passed===1 && r.tests[0].outcome==='passed') return 'passed';
  assert.equal(r.failed,1,'invalid interpreter result');
  return 'incorrect';
}

export function validate(data) {
  assert.equal(data.schema,'fairyc.answers/v1');
  assert.equal(data.promptsSHA256,hash(prompts));
  for(const s of [data.model,data.tools]) assert.ok(typeof s==='string' && s.trim());
  assert.ok(Number.isSafeInteger(data.tokenBudget) && data.tokenBudget>0);
  assert.equal(data.runs.length,tasks.length*3);
  const rows=new Map();
  for(const row of data.runs) {
    assert.ok(tasks.some(t=>t.id===row.id) && [1,2,3].includes(row.trial));
    const key=row.id+':'+row.trial;
    assert.ok(!rows.has(key),'duplicate trial');
    assert.ok(Array.isArray(row.attempts) && row.attempts.length>=1 && row.attempts.length<=3);
    let used=0;
    for(const a of row.attempts) {
      assert.ok(typeof a.body==='string' && Number.isSafeInteger(a.tokens) && a.tokens>0);
      assert.ok(Number.isSafeInteger(a.costMicrosUSD) && a.costMicrosUSD>=0);
      used+=a.tokens;
    }
    assert.ok(used<=data.tokenBudget,'over budget');
    rows.set(key,row.attempts);
  }
  return rows;
}

export function evaluate(dir,answers) {
  const seed=readFileSync(join(dir,'private.seed'));
  assert.equal(seed.length,32);
  assert.equal(readFileSync(join(dir,'prompts.json'),'utf8'),prompts);
  const fc=resolve(process.env.FAIRYC);
  const rows=answers===undefined?null:validate(answers);
  const cwd=mkdtempSync(join(tmpdir(),'fairyc-eval-'));
  const runs=[];
  try {
    mkdirSync(join(cwd,'src'));
    mkdirSync(join(cwd,'tests'));
    for(const task of tasks) for(let trial=1;trial<=3;trial++) {
      const tests=cases(task,seed,trial);
      const attempts=rows?rows.get(task.id+':'+trial):[{body:task.body,tokens:0,costMicrosUSD:0}];
      const results=[];
      for(const {body,tokens,costMicrosUSD} of attempts) {
        assert.ok(!results.some(a=>a.outcome==='passed'),'attempt after success');
        let outcome;
        try { outcome=check(fc,cwd,task,body,tests); }
        catch(error) {
          if(error.code!=='ETIMEDOUT' || !rows) throw error;
          outcome='timeout';
        }
        if(!rows) assert.equal(outcome,'passed',task.id+' reference: '+outcome);
        results.push({outcome,tokens,costMicrosUSD,bodySHA256:hash(body)});
      }
      runs.push({id:task.id,trial,testsSHA256:hash(tests),results});
    }
  } finally { rmSync(cwd,{recursive:true,force:true}); }
  const tally=items=>({
    trials:items.length,
    first:items.filter(r=>r.results[0].outcome==='passed').length,
    solved:items.filter(r=>r.results.at(-1).outcome==='passed').length
  });
  const groups=Object.fromEntries(Object.keys(bank).map(group=>
    [group,tally(runs.filter(run=>run.id.startsWith(group+'-')))]));
  const {first,solved}=tally(runs);
  const attempts=runs.flatMap(r=>r.results);
  const blocked=attempts.filter(a=>a.outcome==='blocked').length;
  return {schema:'fairyc.task-results/v1',kind:rows?'model':'reference',compilerSHA256:hash(readFileSync(fc)),
    promptsSHA256:hash(prompts),seedSHA256:hash(seed),bankSHA256:hash(readFileSync(new URL('./bank.mjs',import.meta.url))),
    ...(rows && {model:answers.model,tools:answers.tools,tokenBudget:answers.tokenBudget}),
    trials:runs.length,first,solved,groups,blocked,repairs:attempts.length-runs.length,
    tokens:attempts.reduce((n,a)=>n+a.tokens,0),costMicrosUSD:attempts.reduce((n,a)=>n+a.costMicrosUSD,0),
    semanticTargetsMet:rows?first>=240 && solved>=285:null,runs};
}

if(process.argv[1]===fileURLToPath(import.meta.url)) {
  const [mode,dir,file,...extra]=process.argv.slice(2);
  assert.ok(dir && !extra.length && (mode==='score'?file:['prepare','reference'].includes(mode)&&!file));
  if(mode==='prepare') prepare(dir);
  else process.stdout.write(json(evaluate(dir,mode==='score'?JSON.parse(readFileSync(file)):undefined)));
}
