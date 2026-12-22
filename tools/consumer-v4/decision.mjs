// A review is approved outside the evidence directory. Hashes prove identity,
// not who ran a test. This module never executes a submitted program or log.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {lstatSync, readFileSync, readdirSync} from 'node:fs';
import {join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';

const external = ['physicalBoard','independentOperator','agent','windows'];
const local = ['diagnostics','linuxPool','chrome','dawnReplay','poll','timer','sv39','longMode'];
const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const fields = (obj, names) => assert.deepEqual(Object.keys(obj).sort(), [...names].sort());
const digest = s => assert.ok(typeof s==='string' && /^[a-f0-9]{64}$/.test(s), 'invalid SHA-256');
const encode = obj => JSON.stringify(obj,null,2)+'\n';

function bytes(path, limit=256*1024*1024) {
  const stat=lstatSync(path);
  assert.ok(stat.isFile() && stat.size>0 && stat.size<=limit,'invalid evidence file '+path);
  return readFileSync(path);
}
function parse(data) {
  const obj=JSON.parse(data);
  // Reject duplicate keys and alternate number encodings in reviewed records.
  assert.ok(data.equals(Buffer.from(encode(obj))),'expected canonical JSON');
  return obj;
}
function directory(path) {
  assert.ok(lstatSync(path).isDirectory(),'expected directory '+path);
  return readdirSync(path).sort();
}

export function kitIdentity(dir) {
  const sums=bytes(join(dir,'SHA256SUMS'),4<<20);
  const files=new Map();
  for(const line of sums.toString().trimEnd().split('\n')) {
    const match=/^([0-9a-f]{64})  \.\/(.+)$/.exec(line);
    assert.ok(match,'invalid manifest line');
    const [,sha,name]=match;
    const parts=name.split('/');
    assert.ok(parts.every(s=>/^[a-zA-Z0-9_.-]+$/.test(s) && s!=='.' && s!=='..') && !files.has(name),'invalid manifest path');
    let parent=dir;
    for(const part of parts.slice(0,-1)) {
      parent=join(parent,part);
      assert.ok(lstatSync(parent).isDirectory());
    }
    const data=bytes(join(dir,name));
    assert.equal(hash(data),sha,name);
    files.set(name,sha);
  }
  const windows=files.has('bin/fairyc.exe');
  const programs=windows?['bin/fairyc.exe','bin/fairyc-lsp.exe']:['bin/fairyc','bin/fairyc-lsp','bin/probe'];
  for(const file of ['REVISION','IDENTITY',...programs]) assert.ok(files.has(file),file);
  const version=bytes(join(dir,'IDENTITY')).toString();
  const m=/^Fairy C Stage 0\nproduct: (\S+)\ncompiler: [^\n]+\nsdk: (\S+) (\S+)\nlanguage: (\S+)\ndefault console: fairyc-language\/23 \(SDK (\S+)\)\nruntime: (\S+)\nrevision: ([a-f0-9]{40})\nmodified: false\n$/.exec(version);
  assert.ok(m,'invalid compiler identity');
  const [,product,identity,sdkVersion,language,consoleSDK,runtime,revision]=m;
  assert.equal(bytes(join(dir,'REVISION')).toString(),revision+'\n');
  return {revision,product,sdk:{identity,version:sdkVersion,language_revision:language,runtime_abi:runtime,consoleSDK},
    manifest:hash(sums),version,platforms:windows?{'win32/x64':{compiler:files.get('bin/fairyc.exe'),lsp:files.get('bin/fairyc-lsp.exe')}}:{'linux/x64':{compiler:files.get('bin/fairyc'),lsp:files.get('bin/fairyc-lsp'),probe:files.get('bin/probe')}}};
}

// Reuse the release verifier, including installed file lists, original smoke
// receipts, upgrade evidence, archive contents and checksum sidecars.
export async function releaseIdentity(dir) {
  const {combinePlatformRecords}=await import('../release-candidate-record.mjs');
  const [linux,windows]=['linux','windows'].map(name=>parse(bytes(join(dir,name+'.json'),16<<20)));
  const record=await combinePlatformRecords(linux,windows,dir);
  const platforms={};
  for(const [name,{archive,installed}] of Object.entries(record.platforms)) {
    const ext=name==='win32/x64'?'.exe':'';
    platforms[name]={compiler:installed.files_sha256['fairyc'+ext],lsp:installed.files_sha256['fairyc-lsp'+ext],archive:archive.sha256};
    Object.values(platforms[name]).forEach(digest);
  }
  return {revision:record.revision,product:record.version,sdk:record.sdk,platforms};
}

// Check materialized outputs as well as the pinned report. Poll and timer
// samples are embedded directly in the report by the compiled probe.
function verifyLocalLane(dir,name,e,compiler) {
  const check=(file,sha)=>{
    digest(sha);
    assert.equal(hash(bytes(join(dir,file))),sha,file);
  };
  switch(name) {
    case 'diagnostics': {
      assert.equal(e.length,8);
      const raw=bytes(join(dir,'diagnostics.jsonl')).toString().trimEnd();
      assert.deepEqual(raw.split('\n').map(s=>JSON.parse(s)),e);
      break;
    }
    case 'linuxPool':
      for(const width of [1,2,4,8]) {
        const file=width+'/test';
        const sha=hash(bytes(join(dir,'pool',file)));
        assert.ok(e.log.split('\n').includes(sha+'  '+file),'pool binary '+width);
      }
      break;
    case 'chrome':
      check('web/committed.bin',e.packet);
      check('web/canvas.png',e.screenshot);
      for(const asset of ['frame.mjs','worker.mjs','batch.mjs','kernel.mjs','kernel.wasm','renderer.mjs','scene.bin','scene.wgsl','game.mjs'])
        check('web/'+asset,e.assets['/'+asset]);
      if(e.scenario) check('web/scenario.mjs',e.assets['/scenario.mjs']);
      digest(e.metadata);
      digest(e.assets['/brownie/fairyc.wasm']);
      break;
    case 'dawnReplay':
      check('native/render',e.binary);
      check('native/scene.bin',e.packet);
      check('native/native.rgba',e.pixels);
      break;
    case 'poll':
    case 'timer':
      assert.equal(e.compilerSHA256,compiler);
      assert.equal(e.schema,name==='timer'?'fairyc.rv64-irq/v1':'fairyc.rv64-boot/v1');
      for(const mode of ['development','release']) {
        const profile=e.profiles[mode];
        digest(profile.elfSHA256);
        for(const samples of [profile.preEntryTicks,profile.kernelTicks]) {
          assert.equal(samples.length,name==='poll'?100:1);
          assert.ok(samples.every(n=>Number.isSafeInteger(n)&&n>=0));
        }
        if(name==='timer') {
          assert.equal(profile.delivered,100000);
          assert.equal(profile.dropped,35999);
        }
      }
      break;
    case 'sv39':
    case 'longMode':
      for(const mode of ['development','release']) {
        for(const ext of ['elf','trace','log',name==='sv39'?'faults':'iso']) {
          const file=mode+'.'+ext;
          check(name+'/'+file,e.files[file]);
        }
      }
  }
}
function localEvidence(candidate,dir) {
  const raw=bytes(join(dir,'report.json'),16<<20);
  const r=parse(raw);
  assert.equal(r.schema,'fairyc.consumer/v1');
  assert.equal(r.decision,'experimental');
  assert.equal(r.commit,candidate.revision);
  assert.equal(r.version,candidate.version);
  assert.equal(r.manifest,candidate.manifest);
  fields(r.host,["platform","arch","cpu","node","release"]);
  for(const value of Object.values(r.host)) assert.ok(typeof value==="string" && value.length);
  assert.equal(r.host.platform+'/'+r.host.arch,'linux/x64');
  const {compiler,lsp,probe}=candidate.platforms['linux/x64'];
  assert.deepEqual(r.binaries,{fairyc:compiler,'fairyc-lsp':lsp,probe});
  fields(r.lanes,[...local,...external]);
  for(const name of external) assert.equal(r.lanes[name].status,'not-run',name);
  const lanes={};
  for(const name of local) {
    const lane=r.lanes[name];
    assert.ok(['passed','failed','not-run'].includes(lane.status),name);
    if(lane.status==='passed') {
      assert.ok(lane.evidence && Object.keys(lane.evidence).length,name);
      verifyLocalLane(dir,name,lane.evidence,compiler);
    } else assert.ok(lane.reason,name);
    lanes[name]=lane.status;
  }
  if(lanes.dawnReplay==="passed") {
    assert.equal(lanes.chrome,"passed");
    assert.equal(r.lanes.dawnReplay.evidence.packet,r.lanes.chrome.evidence.packet);
    assert.equal(r.lanes.dawnReplay.evidence.pixels,r.lanes.chrome.evidence.draws.at(-1).hash);
  }
  return {reportSHA256:hash(raw),host:r.host,lanes};
}


function observation(candidate,dir,lane,platform,status) {
  assert.ok(external.includes(lane),'unknown external lane');
  assert.ok(typeof platform==='string' && Object.hasOwn(candidate.platforms,platform),'unexpected platform');
  if(lane==='windows') assert.equal(platform,'win32/x64');
  assert.ok(['passed','failed','unsupported'].includes(status),'invalid status');
  const device=bytes(join(dir,'device.json'),65536);
  const info=parse(device);
  assert.equal(info.platform,platform);
  assert.ok(typeof info.device==='string' && info.device.trim(),'missing device');
  const inputSHA256=hash(bytes(join(dir,'input.bin')));
  const logSHA256=hash(bytes(join(dir,'run.log')));
  const hashes={deviceSHA256:hash(device),inputSHA256,logSHA256};
  const receipt={schema:'fairyc.observation/v1',lane,platform,status,
    revision:candidate.revision,product:candidate.product,sdk:candidate.sdk,
    binaries:candidate.platforms[platform],candidateSHA256:hash(encode(candidate)),...hashes};
  return {receipt,summary:{platform,device:info.device,status,...hashes}};
}

function externalEvidence(candidate,root) {
  const result={};
  const seen=new Set();
  for(const name of directory(root)) {
    assert.ok(external.includes(name),'unknown external lane '+name);
    const dir=join(root,name);
    assert.deepEqual(directory(dir),['device.json','input.bin','receipt.json','run.log']);
    const raw=bytes(join(dir,'receipt.json'),65536);
    const receipt=parse(raw);
    const expected=observation(candidate,dir,name,receipt.platform,receipt.status);
    assert.deepEqual(receipt,expected.receipt);
    assert.ok(!seen.has(receipt.logSHA256),'reused raw log');
    seen.add(receipt.logSHA256);
    result[name]={...expected.summary,receiptSHA256:hash(raw)};
  }
  for(const name of external) result[name]??={status:'not-run'};
  return result;
}
export function review(candidate,dir) {
  const kit=!!candidate.manifest && !!candidate.platforms['linux/x64'];
  assert.deepEqual(directory(dir),kit?['external','local']:['external']);
  if(kit) directory(join(dir,'local'));
  return {schema:'fairyc.review/v1',candidate,candidateSHA256:hash(encode(candidate)),
    local:kit?localEvidence(candidate,join(dir,'local')):null,
    external:externalEvidence(candidate,join(dir,'external'))};
}

export function decide(current,approved) {
  digest(approved);
  assert.equal(hash(encode(current)),approved,'review digest mismatch');
  const counts={passed:0,failed:0,'not-run':0,unsupported:0};
  for(const lane of Object.values(current.external)) counts[lane.status]++;
  return {...current,schema:'fairyc.decision/v1',reviewSHA256:approved,externalCounts:counts,decision:'experimental'};
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  const [mode,source,dir,command,...args]=process.argv.slice(2);
  assert.ok(['--kit','--release'].includes(mode) && dir &&
    (command==='--draft' && args.length===0 || command==='--verify' && args.length===1 ||
     command==='--observe' && args.length===3),
    'usage: decision.mjs --kit|--release SOURCE DIR (--draft | --verify SHA256 | --observe LANE PLATFORM STATUS)');
  const candidate=mode==='--kit'?kitIdentity(source):await releaseIdentity(source);
  if(command==='--observe') {
    process.stdout.write(encode(observation(candidate,dir,...args).receipt));
  } else {
    const current=review(candidate,dir);
    process.stdout.write(encode(command==='--draft'?current:decide(current,args[0])));
  }
}
