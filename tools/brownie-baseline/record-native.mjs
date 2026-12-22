// Producer only. Execute fresh, locally linked native and reference libraries.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {mkdirSync,mkdtempSync,readFileSync,writeFileSync,renameSync,rmSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {kitIdentity} from '../consumer-v4/decision.mjs';
import {checkControl,compare,controlDigest} from './review.mjs';
import {migrated} from './migrate24.mjs';
import {checkNative} from './pair.mjs';
import {request,native} from './run.mjs';

const use24=process.argv[8]==='--language24';
assert.equal(process.argv.length,use24?9:8,'usage: node record-native.mjs KIT CONTROL BUNDLE OBJECTS LINKED NEW_DIR [--language24]');
const [kit,path,bundle,objects,linked,out]=process.argv.slice(2,8).map(x=>resolve(x));
const hash=x=>createHash('sha256').update(x).digest('hex');
const candidate=kitIdentity(kit);
const control=JSON.parse(readFileSync(path));
checkControl(control);
const {identity}=control;
const adapter=hash(readFileSync(join(kit,'bin/fairyc-brownie')));
assert.ok(readFileSync(join(kit,'SHA256SUMS'),'utf8').split('\n').includes(adapter+'  ./bin/fairyc-brownie'));
const verified=file=>{
  const bytes=readFileSync(join(bundle,file));
  assert.equal(hash(bytes),identity.files[file],file);
  return bytes;
};
const spec=JSON.parse(verified('web/parity.json'));
const input=Buffer.concat(spec.vectors.map(v=>request(v,spec.profiles[v.profile])));
const dir=mkdtempSync(out+'.tmp-');
try {
  const work=join(dir,'work');
  mkdirSync(work);
  for(const h of ['brownie_engine_v1.h','brownie_v5.h'])
    writeFileSync(join(work,h),verified('native/include/'+h));
  writeFileSync(join(dir,'control.json'),readFileSync(path));
  for(const profile of ['native','reference']) {
    const file=name=>readFileSync(join(objects,profile,name));
    const build=JSON.parse(file('fc5.json'));
    assert.equal(build.schema,'fairyc.fc5-native/v1');
    assert.equal(build.revision,candidate.revision);
    assert.equal(build.modified,'false');
    assert.equal(build.adapter,adapter);
    assert.equal(build.profile,profile);
    assert.equal(build.language,use24?migrated.language:identity.language);
    if(use24) checkNative(build,profile,candidate.revision,adapter);
    assert.equal(build.engine,use24?migrated.engine:identity.engine);
    assert.equal(build.lock,use24?migrated.lock:identity.files['engine/fairy.lock']);
    assert.equal(build.header,hash(file('fc5.h')));
    assert.equal(build.object,hash(file('fc5.o')));
    assert.equal(build.flags.includes('-fno-tree-vectorize'),profile==='reference');
    const lib=readFileSync(join(linked,profile,'libbrownie.so.5'));
    mkdirSync(join(work,profile+'-lib'));
    writeFileSync(join(work,profile+'-lib','libbrownie.so.5'),lib);
    const rows=native(work,profile,input,spec);
    const receipt={schema:'fairyc.brownie-observation/v1',control:controlDigest,
      revision:candidate.revision,compiler:candidate.platforms['linux/x64'].compiler,
      sdk:candidate.sdk,profile,target:build.target,engine:build.engine,lock:build.lock,
      options:hash(JSON.stringify(build.flags)),host:hash(readFileSync(join(linked,'src/tools/abi5/host.c'))),
      lanes:hash(readFileSync(join(linked,'src/tools/abi5/lanes.h'))),runtime:hash(readFileSync(join(linked,'runtime.c'))),artifact:hash(lib),build,rows};
    compare(candidate,control,profile,receipt,lib);
    writeFileSync(join(dir,profile+'.json'),JSON.stringify(receipt,null,2)+'\n');
    writeFileSync(join(dir,profile+'.bin'),lib);
    console.log(profile,rows.length,'matching events');
  }
  rmSync(work,{recursive:true});
  renameSync(dir,out);
} finally {rmSync(dir,{force:true,recursive:true});}
