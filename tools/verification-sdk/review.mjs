// Checkout-side data review. Never import or execute files from the handoff or kit.
import assert from 'node:assert/strict';
import {lstatSync,readFileSync,readdirSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {hash,json} from '../brownie-baseline/pair.mjs';
import {checkTrace} from '../brownie-baseline/migrate24.mjs';
import {decodeNative} from '../brownie-baseline/run.mjs';
import {api,authenticate,cellHash,eventHash,inputs} from './verify.mjs';
import {published} from './published.mjs';

export function checkSubject(manifest,index,release) {
  const {producer,compiler}=manifest;
  assert.match(producer,/^[a-f0-9]{40}$/);
  if(release) {
    assert.deepEqual(index,release.index,'published index mismatch');
    assert.deepEqual(compiler,release.compiler,'published compiler mismatch');
    return 'published';
  }
  assert.equal(index,undefined,'published review requires transfer records');
  assert.match(compiler.product,/^\d+\.\d+\.\d+-dev$/);
  assert.equal(compiler.revision,producer);
  return 'rehearsal';
}

export function checkLock(bytes,report) {
  assert.equal(hash(bytes),report.locked);
  const {native,...source}=JSON.parse(bytes);
  assert.match(report.host,/^[0-9a-f]{64}$/);
  assert.deepEqual(native,{[report.source.target+'/host-release']:report.host});
  assert.equal(hash(JSON.stringify(source,null,2)+'\n'),report.source.migrated.lock,'source lock changed');
}

function evidence(dir,name,expected) {
  const path=join(dir,name),stat=lstatSync(path);
  const limit=name==='libbrownie.so.5'?16<<20:1<<20;
  assert.ok(stat.isFile() && stat.nlink===1 && stat.size>0 && stat.size<=limit,name);
  const bytes=readFileSync(path);
  assert.equal(hash(bytes),expected,name);
  return bytes;
}

export async function review(root,pin,dir,reportPin,transfer) {
  const manifest=authenticate(root,pin);
  const {control,source}=await inputs(root);
  assert.deepEqual(manifest.source,source);
  const files=new Map(manifest.files);
  assert.equal(files.get('bin/fairyc'),manifest.compiler.sha256);
  const index=files.has('inputs/published.json')?json(root,'inputs/published.json'):undefined;
  const subject=checkSubject(manifest,index,transfer?await published(transfer):undefined);
  assert.ok(lstatSync(dir).isDirectory());
  assert.deepEqual(readdirSync(dir).sort(),['cells.bin','effects.json','events','fairy.lock',
    'libbrownie.so.5','probe.bin','verification.json']);
  const report=JSON.parse(evidence(dir,'verification.json',reportPin));
  assert.equal(report.schema,'fairyc.verification-run/v1');
  assert.equal(report.manifest,pin);
  assert.deepEqual(report.compiler,manifest.compiler);
  assert.deepEqual(report.source,source);
  assert.deepEqual(report.abi,{exports:api,events:eventHash,cells:cellHash});
  evidence(dir,'cells.bin',cellHash);
  evidence(dir,'events',eventHash);
  evidence(dir,'libbrownie.so.5',report.artifact);
  assert.ok(!Object.values(control.identity.files).includes(report.artifact),'control library reused');
  checkTrace(JSON.parse(evidence(dir,'effects.json',report.effects)));
  checkLock(evidence(dir,'fairy.lock',report.locked),report);
  const rows=decodeNative(evidence(dir,'probe.bin',report.probe),json(root,'inputs/parity.json'));
  assert.deepEqual(rows,control.rows);
  assert.deepEqual(report.rows,rows);
  return {schema:'fairyc.verification-review/v1',subject,producer:manifest.producer,
    compiler:manifest.compiler,manifest:pin,report:reportPin,artifact:report.artifact,
    vectors:rows.length,independentOperator:'unverified',approved:false};
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  assert.ok([6,7].includes(process.argv.length),'review.mjs KIT MANIFEST_SHA256 HANDOFF REPORT_SHA256 [TRANSFER]');
  console.log(JSON.stringify(await review(...process.argv.slice(2)),null,2));
}
