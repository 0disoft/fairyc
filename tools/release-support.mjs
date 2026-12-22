// Checkout-side review only. No execution of submitted artifacts or promotion.
import assert from 'node:assert/strict';
import {isDeepStrictEqual} from 'node:util';
import {readFileSync,existsSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {kitIdentity,releaseIdentity,review} from './consumer-v4/decision.mjs';
import {validate} from './web-release/evidence.mjs';
import {brownieReview} from './brownie-baseline/review.mjs';
import {report} from '../examples/scene/report.mjs';

const json=file=>JSON.parse(readFileSync(file));
const ok=condition=>condition?'passed':'failed';

export function windows(run,revision) {
  assert.equal(run.headSha,revision);
  assert.equal(run.workflowName,'Frontend');
  assert.match(run.url,/^https:\/\/github\.com\/0disoft\/fairyc\/actions\/runs\/\d+$/);
  if(run.status!=='completed') return 'in-progress';
  const required=['Go frontend (windows-latest)','Windows native target smoke','Windows portable consumer',
    ...Array.from({length:12},(_,i)=>'Windows Go CLI (shard '+i+')'),
    ...['lexer','parser-a-h','parser-i-r','parser-s-z'].map(g=>'Windows candidate proof ('+g+')')];
  const jobs=new Map(run.jobs.map(j=>[j.name,j.conclusion]));
  if(required.some(k=>jobs.get(k)==='failure')) return 'failed';
  if(required.some(k=>!jobs.has(k)||jobs.get(k)==='skipped')) return 'not-run';
  return ok(run.conclusion==='success' && required.every(k=>jobs.get(k)==='success'));
}

export function rollback(before,after,revision) {
  assert.notEqual(before.commit,revision);
  assert.match(before.commit,/^[a-f0-9]{40}$/);
  const tuple=r=>[r.commit,r.version,r.manifest,r.binaries,r.lanes.chrome.evidence?.metadata,
    r.lanes.chrome.evidence?.assets['/scene.wgsl'],r.lanes.dawnReplay.evidence?.dawn,
    r.lanes.sv39.evidence?.firmware,r.lanes.longMode.evidence?.firmware];
  const statuses=[before,after].flatMap(r=>['diagnostics','linuxPool','chrome','dawnReplay','poll','timer','sv39','longMode']
    .map(k=>r.lanes[k].status));
  if(statuses.includes('failed')) return 'failed';
  if(!statuses.every(s=>s==='passed')) return 'not-run';
  for(const r of [before,after]) for(const hash of tuple(r).slice(4)) assert.match(hash,/^[a-f0-9]{64}$/);
  return ok(isDeepStrictEqual(tuple(before),tuple(after)));
}

export function linuxState(path,revision) {
  const markers=['revision','failed','passed'].filter(name=>existsSync(path('linux/'+name)));
  if(!markers.length) return 'not-run';
  assert.equal(markers.length,1,'conflicting Linux results');
  const [marker]=markers;
  assert.equal(readFileSync(path('linux/'+marker),'utf8'),revision+'\n');
  if(marker==='revision') return 'in-progress';
  if(marker==='failed') return 'failed';
  const r=JSON.parse(readFileSync(path('linux/linux.log'),'utf8').trimEnd().split('\n').at(-1));
  assert.equal(r.schema,'fairyc.phase2-linux-evidence/v5');
  return ok(r.complete===true && r.passedCases.length>0 && !r.errors.length && !r.missing.length && !r.skipped.length);
}

export function checkReleaseIdentity(candidate,release) {
  assert.equal(release.revision,candidate.revision);
  const dev=/^(\d+\.\d+\.\d+)-dev$/.exec(candidate.product);
  assert.equal(release.product,dev?'v'+dev[1]:candidate.product);
  for(const key of ['identity','version','language_revision','runtime_abi']) assert.equal(release.sdk[key],candidate.sdk[key]);
}

export async function qualify(kit,dir) {
  const candidate=kitIdentity(kit);
  const {revision,product}=candidate;
  const path=name=>join(dir,name);
  const data=name=>json(path(name));
  const evidence=review(candidate,path('cycle/evidence'));
  const rows=[];
  function add(os,backend,device,feature,status,required=false) {
    rows.push({os,backend,device,feature,status,required});
  }
  const linux=linuxState(path,revision);
  const brownie=existsSync(path('brownie'))?brownieReview(candidate,path('brownie')):null;
  add('Ubuntu','Brownie 3.70','amd64','control parity',brownie?'passed':'not-run');
  for(const profile of ['native','reference','scalar']) {
    const device=profile==='scalar'?'wasm32':'amd64';
    add('Ubuntu',profile,device,'candidate observations',brownie?.observations[profile].status??'not-run');
    add('Ubuntu',profile,device,'engine rebuild','not-run');
  }
  add('Ubuntu','Go','amd64','full',linux,true);
  add('Windows','Actions','amd64','full',existsSync(path('windows.json'))?windows(data('windows.json'),revision):'not-run',true);
  add('Ubuntu','portable kit','amd64','restore',existsSync(path('cycle/restored/report.json'))?
    rollback(data('cycle/before/report.json'),data('cycle/restored/report.json'),revision):'not-run',true);
  add('Windows','Brownie native','amd64','game','unsupported');
  for(const [name,status] of Object.entries(evidence.local.lanes)) {
    const [backend,device]=({chrome:['WebGPU','Chrome'],dawnReplay:['Dawn','replay'],
      longMode:['QEMU','x86_64'],poll:['QEMU','rv64'],timer:['QEMU','rv64'],sv39:['QEMU','rv64']})[name]||['native',evidence.local.host.cpu];
    add('Ubuntu',backend,device,name,status,name==='diagnostics');
  }
  for(const [name,r] of Object.entries(evidence.external))
    add(r.platform||'external','consumer',r.device||'unrecorded',name,r.status,name==='independentOperator');
  if(existsSync(path('web.json'))) {
    const web=data('web.json');
    validate(web,revision);
    for(const [name,p] of Object.entries(web.profiles))
      for(const [key,c] of Object.entries(p.checks)) add('Ubuntu',web.target,key,name,c.status);
  } else add('Ubuntu','Wasm','browser','web profiles','not-run');
  let scene;
  if(existsSync(path('fullScene/5.json'))) {
    const plan=data('fullScene/plan.json');
    assert.equal(plan.mode,'full');
    assert.equal(plan.compiler,candidate.platforms['linux/x64'].compiler);
    scene=report(plan,Array.from({length:5},(_,i)=>data('fullScene/'+(i+1)+'.json')));
  }
  add('Ubuntu','WebGPU',scene?.device||'unrecorded','cadence',scene?ok(scene.cadenceTargetMet):'not-run');
  const release=existsSync(path('transfer'))?await releaseIdentity(path('transfer')):null;
  if(release) checkReleaseIdentity(candidate,release);
  add('Ubuntu+Windows','installed','amd64','release archives and upgrade',release?'passed':'not-run',true);
  return {schema:'fairyc.support/v1',revision,product,evidence,release,scene,brownie,rows,
    decision:rows.some(r=>r.required && r.status!=='passed')?'hold':'manual-review',optional:'experimental'};
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  assert.equal(process.argv.length,4);
  console.log(JSON.stringify(await qualify(...process.argv.slice(2)),null,2));
}
