// Local qualification of trusted builds. The pair gate replays the scalar module.
// Never use this command to run downloaded evidence or to activate a deployment.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {existsSync,statSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {kitIdentity,releaseIdentity,review} from '../consumer-v4/decision.mjs';
import {verifyPlatformRecord} from '../release-candidate-record.mjs';
import {linuxState,rollback,windows} from '../release-support.mjs';
import {validate} from '../web-release/evidence.mjs';
import {hash,json,read,migrated,pair} from './pair.mjs';
import {gate} from './gate.mjs';
import {summarize} from './compare.mjs';

const archive='pkg/fairyc-consumer-linux-amd64.tar.gz';

const digest=(root,file)=>hash(read(root,file));
const size=(root,file)=>statSync(join(root,file)).size;
// The consumer report identifies the archive it ran, not the paired build.
// Compare its two shipped trees with the inventory verified by gate().
export function checkConsumerArchive(file,files) {
  const shipped=Object.keys(files).filter(name=>name.startsWith('native/')||name.startsWith('web/'));
  const names=execFileSync('tar',['-tzf',file],{encoding:'utf8'}).trimEnd().split('\n');
  assert.deepEqual(names.filter(name=>!name.endsWith('/')).sort(),shipped.sort(),'consumer archive file list differs');
  for(const name of shipped) {
    const entry=files[name];
    if(entry.link) {
      const line=execFileSync('tar',['-tvzf',file,'--',name],{encoding:'utf8'});
      assert.ok(line.startsWith('l') && line.endsWith(' '+name+' -> '+entry.link+'\n'),name);
    } else {
      const data=execFileSync('tar',['-xOzf',file,'--',name],{maxBuffer:64<<20});
      assert.equal(hash(data),entry.sha256,'consumer archive differs from paired build: '+name);
    }
  }
}


export function decide(rows) {
  if(rows.some(r=>r.required && r.status==='failed')) return 'stop';
  return rows.length && rows.every(r=>!r.required || r.status==='passed')?'manual-review':'hold';
}

export function measurements(dir,library,controlHash,candidateHash) {
  const control=join(dir,'control.so');
  assert.equal(hash(read(library,"")),candidateHash);
  assert.equal(digest(dir,'control.so'),controlHash);
  const host=read(dir,'1.boot').toString();
  assert.match(host,/^[a-f0-9-]{36}\nCpus_allowed_list:\s+[\d,-]+\n$/);
  const sets=[],seen=new Set();
  for(const i of ['1','2','3']) {
    assert.equal(read(dir,i+'.boot').toString(),host);
    const sums=read(dir,i+'/libraries.sha256').toString().trimEnd().split('\n').map(line=>line.split(' ')[0]);
    assert.deepEqual(sums,[controlHash,candidateHash]);
    const raw=hash(Buffer.concat(Array.from({length:5},(_,n)=>['cpu','0.wall','1.wall'].map(ext=>read(dir,i+'/'+(n+1)+'.'+ext))).flat()));
    assert.ok(!seen.has(raw),'duplicate performance set');
    seen.add(raw);
    const result=summarize(join(dir,i),control,library);
    assert.deepEqual(result,json(dir,i+'/summary.json'));
    assert.equal(Object.keys(result.metrics).length,26);
    if(sets.length) assert.deepEqual(Object.keys(result.metrics).sort(),Object.keys(sets[0].metrics).sort());
    sets.push({...result,raw});
  }
  return {host:hash(host),sets,hold:[...new Set(sets.flatMap(s=>s.hold))]};
}

export async function transition(root) {
  const path=f=>join(root,f),has=f=>existsSync(path(f)),load=f=>json(root,f);
  const kit=kitIdentity(path('pkg/kit')), {revision,product}=kit;
  const rows=[],add=(feature,status,required=true)=>rows.push({feature,status,required});
  const kitSHA256=digest(root,archive);
  assert.equal(hash(execFileSync('tar',['-xOzf',path(archive),'./SHA256SUMS'])),kit.manifest);
  const report={schema:'fairyc.brownie-transition/v1',revision,product,kitSHA256,manifest:kit.manifest,
    sdk:kit.sdk,platform:'linux/x64',bytes:{kit:size(root,archive)},rows};
  add('Ubuntu full',linuxState(path,revision));
  add('Windows full',has('windows.json')?windows(load('windows.json'),revision):'not-run');
  const paired=has('p0/gate.json');
  if(paired) {
    const evidence=await gate(path('p0'),true);
    assert.deepEqual(evidence,load('p0/gate.json'));
    assert.deepEqual(kitIdentity(path('p0/pkg/kit')),kit);
    assert.equal(evidence.revision,revision);
    report.paired={...evidence.suite,events:evidence.events,report:evidence.report,
      native:evidence.receipts.native.librarySha256,reference:evidence.receipts.reference.librarySha256,
      wasm:evidence.wasm,scalar:evidence.scalar,engine:evidence.engine};
    report.bytes.wasm=size(root,'p0/web/fairyc.wasm');
    report.bytes.scalar=size(root,'p0/web/scalar.wasm');
    report.bytes.native=size(root,'p0/candidate/native/lib/libbrownie.so.5');
  }
  add('language 24 engine rebuild and consumer parity',paired?'passed':'not-run');
  if(has('performance')) {
    assert.ok(paired);
    const sums=read(root,'performance/inputs').toString().trimEnd().split('\n').map(l=>l.split(' ')[0]);
    assert.deepEqual(sums,[digest(root,'p0/gate.json'),kitSHA256]);
    report.performance=measurements(path('performance'),path('p0/candidate/native/lib/libbrownie.so.5'),
      load('p0/brownie/control.json').identity.files['native/lib/libbrownie.so.5'],report.paired.native);
  }
  add('performance',!report.performance?'not-run':report.performance.hold.length?'regression':'passed');
  if(has('cycle/evidence/local/report.json')) {
    const evidence=review(kit,path('cycle/evidence'));
    report.local=evidence.local.lanes;
    for(const name of ['diagnostics','linuxPool','chrome','dawnReplay','poll','timer','sv39','longMode'])
      add(name,report.local[name]);
  } else add('local game and boot','not-run');
  add('portable rollback',has('cycle/restored/report.json')?rollback(load('cycle/before/report.json'),load('cycle/restored/report.json'),revision):'not-run');
  if(has('web.json')) {
    const web=load('web.json');
    validate(web,revision);
    for(const [name,profile] of Object.entries(web.profiles)) add('web '+name,profile.verified?'passed':'not-run',name!=='projection');
  } else add('web','not-run');
  if(has('recovery/complete')) {
    assert.ok(paired);
    const dir=path('recovery');
    const hashes=read(dir,'complete').toString().trimEnd().split('\n').map(l=>l.split(' ')[0]);
    assert.deepEqual(hashes,['before.lock','candidate.lock','paired.json','consumers.json','switch.log','control/bundle.json'].map(f=>digest(dir,f)));
    assert.equal(digest(dir,'before.lock'),load('p0/brownie/control.json').identity.files['engine/fairy.lock']);
    assert.equal(digest(dir,'candidate.lock'),migrated.lock);
    assert.equal(digest(dir,'paired.json'),digest(root,'p0/gate.json'));
    const control=load('recovery/control/web/web-build.json');
    const baseline=load("recovery/control/bundle.json");
    assert.equal(baseline.files["web/web-build.json"].sha256,digest(dir,"control/web/web-build.json"));
    assert.ok(["build_contract","chrome","sdk","parity"].every(k=>baseline.checks[k].passed===true));
    assert.equal(baseline.receipts.native.librarySha256,load("p0/brownie/control.json").identity.files["native/lib/libbrownie.so.5"]);
    assert.equal(control.review,pair.web21);
    assert.equal(control.adapter,load('p0/gate.json').adapter);
    const log=read(dir,'switch.log').toString();
    for(const pass of ['100 isolated session switches','unsupported rollback blocked','failed Chrome invalidates approval'])
      assert.ok(log.includes('PASS '+pass));
    const results=load('recovery/consumers.json');
    assert.deepEqual(results.map(r=>[r.phase,r.version]),[['before','3.60.0'],['candidate','3.70.0'],['rollback','3.60.0']]);
    const previous=digest(dir,'previous.tar.gz');
    assert.deepEqual(results.map(r=>r.sha256),[previous,digest(dir,'candidate.tar.gz'),previous]);
    checkConsumerArchive(join(dir,'candidate.tar.gz'),load('p0/pair.json').files);
    report.bytes.consumer=size(dir,'candidate.tar.gz');
    report.recovery={controlSwitches:100,consumerSHA256:results[1].sha256};
  }
  add('language 21 control reproduction and 100 switches',report.recovery?'passed':'not-run');
  add('candidate unpacked consumer rollback',report.recovery?'passed':'not-run');
  const tag='v'+product.replace(/-dev$/,'');
  for(const [name,platform] of [['linux','linux/x64'],['windows','win32/x64']]) {
    const file='transfer/'+name+'.json';
    if(has(file)) {
      const record=load(file);
      assert.equal(record.platform,platform);
      assert.equal(record.revision,revision);
      assert.equal(record.version,tag);
      await verifyPlatformRecord(record,path('transfer'));
      report.bytes[name]=record.record.archive.bytes;
    }
    add(name+' installed upgrade',has(file)?'passed':'not-run');
  }
  if(has('transfer/linux.json') && has('transfer/windows.json')) {
    const release=await releaseIdentity(path('transfer'));
    assert.equal(release.revision,revision);
    for(const key of ['identity','version','language_revision','runtime_abi']) assert.equal(release.sdk[key],kit.sdk[key]);
    report.platforms=release.platforms;
    if(has('operator/external')) {
      const op=review(release,path('operator')).external.independentOperator;
      if(op.status==='passed') {
        const input=load('operator/external/independentOperator/input.bin');
        assert.deepEqual(input,{kitSHA256,pair:report.paired.report,consumer:report.recovery.consumerSHA256,
          scenarios:['game','boot','approved-candidate-switch','rollback']});
      }
      report.operator=op;
    }
  }
  add('independent game, boot and approved candidate rollback',report.operator?.status??'not-run');
  add('Windows Brownie native','unsupported',false);
  for(const name of ['physical board','Windows hardware GPU','frame target']) add(name,'not-run',false);
  return {...report,decision:decide(rows)};
}
if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  try {
    assert.equal(process.argv.length,3);
    const result=await transition(resolve(process.argv[2]));
    console.log(JSON.stringify(result,null,2));
    if(result.decision==='stop') process.exitCode=1;
  } catch(e) {
    console.log(JSON.stringify({schema:'fairyc.brownie-transition/v1',decision:'stop',reason:e.message}));
    process.exitCode=1;
  }
}
