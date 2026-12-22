// Local verification only. Never create a Brownie deployment manifest.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {copyFileSync,lstatSync,mkdirSync,readdirSync,readlinkSync,symlinkSync,writeFileSync} from 'node:fs';
import {dirname,join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {kitIdentity} from '../consumer-v4/decision.mjs';
import {brownieReview} from './review.mjs';
import {checkNative,checkWeb,hash,json,migrated,pair,read,web} from './pair.mjs';
import {stageWeb} from './stage-web.mjs';

const save=(dir,file,obj)=>writeFileSync(join(dir,file),JSON.stringify(obj,null,2)+'\n',{flag:'wx'});
const profiles=['native','reference'];
function inventory(dir) {
  const result={};
  for(const part of [...profiles,'web']) {
    for(const entry of readdirSync(join(dir,part),{recursive:true}).sort()) {
      const name=join(part,entry),file=join(dir,name),stat=lstatSync(file);
      if(stat.isDirectory()) continue;
      if(stat.isSymbolicLink()) {
        assert.ok(profiles.includes(part) && entry==='lib/libbrownie.so');
        assert.equal(readlinkSync(file),'libbrownie.so.5');
        result[name]={link:'libbrownie.so.5'};
      } else {
        assert.ok(stat.isFile());
        result[name]={sha256:hash(read(dir,name))};
      }
    }
  }
  return result;
}

function identities(root) {
  const dir=join(root,'pkg/kit'),kit=kitIdentity(dir);
  const adapter=hash(read(dir,'bin/fairyc-brownie'));
  for(const file of ['pair370.json','web370.json','web370-24.json']) {
    assert.deepEqual(read(dir,'share/brownie/'+file),read(fileURLToPath(new URL('../dev/fairyc-brownie',import.meta.url)),file));
  }
  const build=json(root,'web/web-build.json');
  checkWeb(build,json(root,'web/engine-profile.json'),adapter);
  const lock=read(root,'engine24/fairy.lock');
  assert.equal(hash(lock),migrated.lock);
  const graph=JSON.parse(lock);
  const sourceDigest=graph.packages.find(p=>p.id===graph.root).sourceDigest;
  const {observations}=brownieReview(kit,join(root,'brownie'));
  const receipts={};
  for(const name of profiles) {
    const obj=json(root,'objects/'+name+'/fc5.json');
    checkNative(obj,name,kit.revision,adapter);
    assert.deepEqual(obj,json(root,'brownie/'+name+'.json').build);
    assert.equal(hash(read(root,'objects/'+name+'/fc5.o')),obj.object);
    const librarySha256=hash(read(root,'linked/'+name+'/libbrownie.so.5'));
    assert.equal(librarySha256,observations[name].artifact);
    receipts[name]={version:web.version,abiRevision:5,compilerRevision:kit.revision,sourceDigest,
      librarySha256,target:pair.target,profile:name==='native'?'native':'scalar-reference'};
  }
  return {receipts,build};
}

export function verifyPair(root) {
  const dir=join(root,'candidate'),{receipts,build}=identities(root);
  const files=inventory(dir);
  for(const name of profiles) {
    assert.deepEqual(json(dir,name+'/receipt.json'),receipts[name]);
    assert.equal(files[name+'/lib/libbrownie.so.5'].sha256,receipts[name].librarySha256);
  }
  const record=json(dir,'web/build.json');
  assert.equal(record.nativeSHA256,receipts.native.librarySha256);
  assert.equal(record.fairyRevision,receipts.native.compilerRevision);
  assert.deepEqual(json(dir,'web/web-build.json'),build);
  for(const [name,sum] of Object.entries(build.sha256)) {
    assert.equal(files['web/'+name].sha256,sum,name);
    assert.equal(hash(read(root,'web/'+name)),sum,name);
  }
  for(const [name,info] of Object.entries(files)) {
    if(name.startsWith('web/') && name!=='web/build.json') assert.equal(record.sha256[name.slice(4)],info.sha256,name);
  }
  return {files,receipts,web_build:files['web/build.json'].sha256};
}

function stage(root,control) {
  const dir=join(root,'candidate');
  const manifest=read(control,'bundle.json');
  assert.equal(hash(manifest),pair.controlManifest);
  const {files}=JSON.parse(manifest);
  const {receipts}=identities(root);
  mkdirSync(dir);
  for(const [name,info] of Object.entries(files)) {
    const file=join(dir,name),part=name.split('/')[0];
    if(part==='web') {
      assert.equal(hash(read(control,name)),info.sha256,name);
      continue;
    }
    assert.ok(profiles.includes(part));
    if(name===part+'/receipt.json' || name.startsWith(part+'/lib/')) continue;
    assert.equal(hash(read(control,name)),info.sha256,name);
    mkdirSync(dirname(file),{recursive:true});
    copyFileSync(join(control,name),file);
  }
  for(const name of profiles) {
    const lib=join(dir,name,'lib');
    mkdirSync(lib);
    copyFileSync(join(root,'linked',name,'libbrownie.so.5'),join(lib,'libbrownie.so.5'));
    symlinkSync('libbrownie.so.5',join(lib,'libbrownie.so'));
    save(dir,name+'/receipt.json',receipts[name]);
  }
  const manifestText=read(root,'engine24/fairy.toml').toString();
  const marker='version = "'+web.version+'"';
  assert.equal(manifestText.split(marker).length,2);
  const ordered=['fairy.toml',...Object.keys(web.engine).filter(n=>n.startsWith('src/')).sort()];
  const normalized=hash(ordered.map(n=>(n==='fairy.toml'?hash(manifestText.replace(marker,'version = ""')):web.engine[n])+'  '+n+'\n').join(''));
  stageWeb(join(control,'web'),join(root,'web'),join(dir,'web'),receipts.native,normalized);
}

function run(root,brownie,control) {
  stage(root,control);
  const dir=join(root,'candidate'),native=join(dir,'native'),browser=join(dir,'web');
  const before=verifyPair(root);
  const checks={pair_contract:{passed:true}};
  function check(name,tool,...args) {
    const output=execFileSync(tool,args,{cwd:brownie,timeout:900000,maxBuffer:32<<20,encoding:'utf8',
      env:{...process.env,PYTHONOPTIMIZE:'',PYTHONDONTWRITEBYTECODE:'1',LD_LIBRARY_PATH:''}});
    writeFileSync(join(root,name+'.log'),output,{flag:'wx'});
    checks[name]={passed:true,log_sha256:hash(output)};
    return output;
  }
  const sdk=check('sdk','/usr/bin/python3','-B','tools/verify-abi5.py',native);
  checks.sdk.passed_checks=sdk.split('\n').filter(line=>line.startsWith('PASS ')).length;
  const report=JSON.parse(check('chrome','node','tools/web/verify.cjs','--sdk',native,'--web-dir',browser));
  assert.ok(report.planSession.cancelAfterFirst && report.planSession.preparations.repeated===0);
  assert.equal(report.singleWorker.requests,1);
  assert.deepEqual(report.linkedStops,['complete','host','deferred','trap']);
  assert.ok(report.snapshotPreflight.verified.includes('linked'));
  assert.equal(report.bytesProfile.capacity,json(native,'spec/targets.json').interfaces.typed.bytes_capacity);
  Object.assign(checks.chrome,{browser:report.chrome,snapshot_preflight:report.snapshotPreflight,
    typed_replay:report.typedReplay,sprite_batch_v2:report.sprite_batch_v2,plan_session:report.planSession});
  const parity=check('parity','/usr/bin/python3','-B','tools/verify-abi5-reference.py',native,join(dir,'reference'),'--web-dir',browser);
  assert.match(parity,/^PASS 6150 native\/reference events/m);
  checks.parity.comparisons=JSON.parse(parity.split('\n')[0]);
  const external=check('consumers','/usr/bin/python3','-B','tools/verify-abi5-consumers.py',dir);
  assert.match(external,/PASS extracted Worker/);
  assert.deepEqual(verifyPair(root),before);
  const targets={};
  for(const [name,cases] of Object.entries(json(native,'spec/target-matrix.json'))) {
    if(name==='_modes') continue;
    const target=targets[name]={verified:[],unsupported:[],unverified:[]};
    for(const [id,status] of Object.entries(cases)) {
      assert.ok(['supported','unsupported'].includes(status));
      target[status==='supported'?'verified':'unsupported'].push(id);
    }
    if(name==='native') continue;
    const result=checks.parity.comparisons[name];
    assert.deepEqual(result.differences,[]);
    assert.equal(result.compared,target.verified.length);
    assert.deepEqual(result.unsupported,target.unsupported);
  }
  save(root,'pair.json',{schema:'fairyc.brownie-pair-run/v1',version:web.version,...before,checks,target_verification:targets});
}
if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  assert.equal(process.argv.length,5);
  run(...process.argv.slice(2).map(x=>resolve(x)));
}
