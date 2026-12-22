import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {existsSync,readFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {kitIdentity} from '../consumer-v4/decision.mjs';

const digest=bytes=>createHash('sha256').update(bytes).digest('hex');
export const controlDigest='6546c46b2afee0f7cd5374bfdd4b8db13d039e3d004988665a79d9cecebc2974';
const targets={native:'x86_64-linux-gnu',reference:'x86_64-linux-gnu',scalar:'wasm32-unknown-emscripten'};
const read=file=>JSON.parse(readFileSync(file));

export function checkControl(control) {
  assert.equal(digest(JSON.stringify(control)),controlDigest,'unexpected Brownie 3.70 control');
}

// Compare observed behavior only. Build provenance needs a separate verifier.
export function compare(candidate,control,name,receipt,artifact) {
  assert.ok(Object.hasOwn(targets,name));
  assert.equal(receipt.schema,'fairyc.brownie-observation/v1');
  assert.equal(receipt.profile,name);
  assert.equal(receipt.target,targets[name]);
  assert.equal(receipt.control,controlDigest);
  assert.equal(receipt.revision,candidate.revision);
  assert.notEqual(receipt.revision,control.identity.compiler);
  assert.equal(receipt.compiler,candidate.platforms['linux/x64'].compiler);
  assert.notEqual(receipt.compiler,control.identity.compilerSHA256);
  assert.deepEqual(receipt.sdk,candidate.sdk);
  for(const field of ['engine','host','lock','options','artifact'])
    assert.match(receipt[field],/^[a-f0-9]{64}$/);
  assert.equal(receipt.artifact,digest(artifact));
  assert.ok(artifact.length>0 && !Object.values(control.identity.files).includes(receipt.artifact),
    'control artifact cannot prove a candidate run');
  assert.deepEqual(receipt.rows,control.rows);
}

export function brownieReview(candidate,dir) {
  const control=read(join(dir,'control.json'));
  checkControl(control);
  const observations={};
  for(const name of Object.keys(targets)) {
    const file=join(dir,name+'.json');
    if(!existsSync(file)) {
      observations[name]={status:'not-run'};
      continue;
    }
    const raw=readFileSync(file);
    const receipt=JSON.parse(raw);
    compare(candidate,control,name,receipt,readFileSync(join(dir,name+'.bin')));
    observations[name]={status:'passed',receiptSHA256:digest(raw),artifact:receipt.artifact};
  }
  return {schema:'fairyc.brownie-review/v1',revision:candidate.revision,
    compiler:candidate.platforms['linux/x64'].compiler,manifest:candidate.manifest,
    control:{sha256:controlDigest,identity:control.identity,vectors:control.rows.length},
    observations,decision:'hold',reason:'independent engine rebuild evidence required'};
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  assert.equal(process.argv.length,4,'usage: node review.mjs KIT EVIDENCE');
  console.log(JSON.stringify(brownieReview(kitIdentity(process.argv[2]),process.argv[3]),null,2));
}
