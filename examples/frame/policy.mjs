import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {readFileSync,writeFileSync} from 'node:fs';
import {release} from 'node:os';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {isDeepStrictEqual} from 'node:util';

const text=file=>readFileSync(file,'utf8');
const digest=data=>createHash('sha256').update(data).digest('hex');
const hash=file=>digest(readFileSync(file));
const sizes=[1,64,1024,4099,65536];
const median=a=>a.slice().sort((x,y)=>x-y)[Math.floor(a.length/2)];

export function cores(list) {
  const ids=[];
  for(const range of list.split(',')) {
    const [lo,hi=lo]=range.split('-').map(Number);
    for(let i=lo;i<=hi;i++) ids.push(i);
  }
  assert.equal(ids.length,4,'pin four physical cores');
  const physical=ids.map(i=>{
    const path='/sys/devices/system/cpu/cpu'+i+'/topology/';
    return text(path+'physical_package_id').trim()+':'+text(path+'core_id').trim();
  });
  assert.equal(new Set(physical).size,4,'SMT siblings cannot count as separate cores');
  return {ids,physical};
}

function identity(dir) {
  const affinity=cores(text('/proc/self/status').match(/Cpus_allowed_list:\s*(\S+)/)[1]);
  const plan=JSON.parse(text(resolve(dir,'batch.json')));
  const cpu=text('/proc/cpuinfo').split('\n').filter(s=>/^(model name|microcode|flags)\s*:/.test(s));
  assert.ok(cpu.length);
  return {schema:'fairyc.frame-calibration/v1',compiler:hash(process.env.FAIRYC),
    kernel:hash(resolve(dir,'batch.c')),header:hash(resolve(dir,'batch.h')),
    executable:hash(resolve(dir,'bench')),plan:hash(resolve(dir,'batch.json')),
    layout:plan.layout,os:release(),device:digest(text('/etc/machine-id')+cpu.join('\n')),affinity};
}

function collect(dir) {
  const subject=identity(dir);
  const hashes=[];
  for(let i=1;i<=5;i++) {
    const data=execFileSync(resolve(dir,'bench'),[],{maxBuffer:8<<20});
    writeFileSync(resolve(dir,i+'.txt'),data);
    hashes.push(digest(data));
    assert.deepEqual(identity(dir),subject);
  }
  writeFileSync(resolve(dir,'calibration.json'),JSON.stringify({subject,hashes},null,2)+'\n');
}


export function parse(data,profile=false) {
  const lines=data.trim().split('\n');
  let pos=0;
  function next(width) {
    const a=lines[pos++].split(' ').map(Number);
    assert.equal(a.length,width);
    assert(a.every(n=>Number.isSafeInteger(n) && n>=0));
    return a;
  }
  const [pid]=next(1);
  assert(pid>0);
  const rows=sizes.map(n=>{
    const [size,hash,count]=next(3);
    assert(size===n && count===(n===1?50000:200));
    const cols=Array.from({length:profile?7:2},()=>[]);
    for(let i=0;i<count;i++) {
      const pair=next(cols.length);
      assert(pair[0]>0 && pair[1]>0);
      pair.forEach((v,j)=>cols[j].push(v));
    }
    const p=n===1?99:50;
    const [serial,frame,...phases]=cols.map(a=>a.sort((x,y)=>x-y)[count*p/100-1]);
    return {n,hash,count,p,serial,frame,phases};
  });
  assert.equal(pos,lines.length);
  return {pid,rows};
}

export function summarize(runs) {
  assert(runs.length===5 && new Set(runs.map(r=>r.pid)).size===5);
  const rows=sizes.map((n,i)=>{
    const a=runs.map(r=>r.rows[i]);
    assert(a.every(r=>r.n===n && r.hash===a[0].hash));
    const samples=a.reduce((s,r)=>s+r.count,0);
    assert(samples>=1000);
    return {n,samples,hash:a[0].hash,p:a[0].p,serialNs:median(a.map(r=>r.serial)),frameNs:median(a.map(r=>r.frame))};
  });
  const single=rows[0];
  const singleOK=single.frameNs*100<=single.serialNs*105;
  return rows.map(r=>({...r,parallel:singleOK && r.n>1 && r.serialNs>=2*r.frameNs}));
}

function load(dir) {
  const {subject,hashes}=JSON.parse(text(resolve(dir,'calibration.json')));
  assert(isDeepStrictEqual(subject,identity(dir)) && hashes.length===5);
  const runs=hashes.map((h,i)=>{
    const data=text(resolve(dir,(i+1)+'.txt'));
    assert.equal(digest(data),h);
    return parse(data);
  });
  return {subject,rows:summarize(runs)};
}

function reportFor(dir) {
  const report=load(dir);
  const profile=parse(text(resolve(dir,'profile.txt')),true);
  report.phaseMedianNs=profile.rows.slice(1).map(({n,phases:[snapshot,dispatch,caller,join,copy]})=>
    ({n,snapshot,dispatch,caller,join,copy}));
  const choose=selector(dir,report.rows);
  for(const row of report.rows) {
    row.mode=choose(row.n);
    assert.equal(execute(dir,row.n,row.mode),row.hash);
  }
  return report;
}

// Load once at host initialization. Reopen after any build or affinity change.
export function openPolicy(dir) {
  let rows=[];
  try { rows=load(dir).rows; }
  catch (error) {
    if (error.code!=='ENOENT') console.error('Frame calibration rejected:',error.message);
  }
  return selector(dir,rows);
}

function selector(dir,rows) {
  const lanes=/^#define FY_BATCH_LANES 4$/m.test(text(resolve(dir,"batch.h")));
  const eligible=new Set(rows.filter(r=>r.parallel).map(r=>r.n));
  return n=>eligible.has(n)?'parallel':lanes && n>=4?'simd':'serial';
}

function execute(dir,n,mode) {
  return Number(execFileSync(resolve(dir,'bench'),[String(n),mode],{encoding:'utf8'}));
}

if(process.argv[1]===fileURLToPath(import.meta.url)) {
  const [command,dir,size]=process.argv.slice(2);
  if(command==='collect') collect(dir);
  else if(command==='report') console.log(JSON.stringify(reportFor(dir),null,2));
  else {
    assert.equal(command,'run');
    const n=Number(size);
    assert(Number.isInteger(n) && n>=1 && n<=65536);
    const mode=openPolicy(dir)(n);
    console.log(JSON.stringify({n,mode,hash:execute(dir,n,mode)}));
  }
}
