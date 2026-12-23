import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {copyFileSync,cpSync,lstatSync,mkdirSync,readFileSync,readdirSync,realpathSync,writeFileSync} from 'node:fs';
import {basename,dirname,join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';

const hash=data=>createHash('sha256').update(data).digest('hex');
const digest=file=>hash(readFileSync(file));
const json=file=>JSON.parse(readFileSync(file));
const script=fileURLToPath(import.meta.url);
const run=(exe,args,options={})=>execFileSync(exe,args,{timeout:300000,maxBuffer:16<<20,...options});

export function inventory(root,dir='') {
  const entries=[];
  for(const name of readdirSync(join(root,dir)).sort()) {
    const path=join(dir,name),file=join(root,path);
    const stat=lstatSync(file);
    if(stat.isDirectory()) entries.push(...inventory(root,path));
    else {
      assert.ok(stat.isFile() && stat.nlink===1,path);
      if(path!=='manifest.json') entries.push([path,digest(file)]);
    }
  }
  return entries;
}

export function authenticate(root,expected) {
  const file=join(root,'manifest.json');
  assert.ok(lstatSync(file).isFile());
  const bytes=readFileSync(file);
  assert.equal(hash(bytes),expected,'untrusted manifest');
  const manifest=JSON.parse(bytes);
  assert.equal(manifest.schema,'fairyc.verification-sdk/v1');
  assert.deepEqual(inventory(root),manifest.files,'SDK contents changed');
  return manifest;
}

export function identity(root) {
  const exe=join(root,'bin/fairyc');
  const version=run(exe,['--version']).toString();
  assert.match(version,/^modified: false$/m);
  const revision=version.match(/^revision: ([a-f0-9]{40})$/m)?.[1];
  const product=version.match(/^product: (\S+)$/m)?.[1];
  assert.ok(product && revision);
  return {revision,product,sha256:digest(exe)};
}

export async function inputs(root) {
  const {pair,migrated}=await import('../brownie-baseline/pair.mjs');
  const {checkControl,controlDigest}=await import('../brownie-baseline/review.mjs');
  const {verifyTree}=await import('../brownie-baseline/migrate24.mjs');
  const dir=join(root,'inputs'),control=json(join(dir,'control.json'));
  checkControl(control);
  const {engine,files,revision,version}=control.identity;
  verifyTree(join(dir,'engine'),engine,files['engine/fairy.lock']);
  assert.equal(digest(join(dir,'parity.json')),files['web/parity.json']);
  for(const h of ['brownie_engine_v1.h','brownie_v5.h'])
    assert.equal(digest(join(dir,'host',h)),files['native/include/'+h]);
  return {control,source:{revision,version,engine,controlDigest,target:pair.target,migrated}};
}

export const api=['bc5_analyze','bc5_engine_execute','bc5_engine_features','bc5_engine_prepare','bc5_engine_release',
    'bc5_engine_tick','bc5_engine_version','bc5_execute_mode','bc5_query_extension','bc_get_api_v5'];
export const eventHash='85fb6b9a0c25ebb36294a865e11ee22d9e366f8b36357c7e3fe32cd43932e529';
export const cellHash='905dbe0a1ec6e36017539ad48e053daeae4801e2cbba4419ef9e261eba19273c';

function checkABI(root,work,lib) {
  const names=run('nm',['-D','--defined-only',lib]).toString().trim().split('\n').map(s=>s.split(/\s+/).at(-1)).sort();
  assert.deepEqual(names,['BROWNIE_5',...api.map(n=>n+'@@BROWNIE_5')]);
  const tests=join(root,'brownie/tests/embed');
  const execute=(file,args=[])=>{
    const exe=join(work,'consumer');
    run('gcc',['-std=c11','-O2','-I',join(work,'host'),file,lib,'-o',exe]);
    return run(exe,args,{cwd:work,env:{LD_LIBRARY_PATH:dirname(lib)}});
  };
  execute(join(root,'tools/brownie-baseline/ranges.c'));
  const cells=execute(join(tests,'abi5_cells.c'),['--dump']);
  run(process.execPath,[join(tests,'abi5_cells.mjs')],{input:cells});
  const events=execute(join(tests,'abi5_reference.c'),['native']);
  writeFileSync(join(work,'events'),events);
  assert.equal(hash(events),eventHash);
  assert.equal(hash(cells),cellHash);
  writeFileSync(join(work,'cells.bin'),cells);
  return {exports:api,events:hash(events),cells:hash(cells)};
}

async function verify(root,expected,out) {
  assert.equal(process.platform+'/'+process.arch,'linux/x64');
  const manifest=authenticate(root,expected);
  const {source,control}=await inputs(root);
  assert.deepEqual(source,manifest.source);
  assert.deepEqual(identity(root),manifest.compiler);
  const work=join(realpathSync(dirname(out)),basename(out));
  assert.ok(work!==root && !work.startsWith(root+'/'),'work must be outside SDK');
  const cli=join(root,'bin/fairyc'),dir=join(root,'inputs');
  console.error('Migrating the reviewed engine and checking effects');
  const trace=run(process.execPath,[join(root,'tools/brownie-baseline/migrate24.mjs'),cli,
    join(dir,'control.json'),join(dir,'engine'),work]);
  writeFileSync(join(work,'effects.json'),trace);
  cpSync(join(dir,'host'),join(work,'host'),{recursive:true});
  copyFileSync(join(dir,'fairy.host.json'),join(work,'fairy.host.json'));
  console.error('Preparing the native release lock');
  run(cli,['prepare','--host-library','--release'],{cwd:work});
  const lock=join(work,'fairy.lock'),locked=digest(lock);
  const doc=json(lock);
  assert.equal(doc.language,'fairyc-language/24');
  assert.equal(doc.packages.find(p=>p.role==='standard-library')?.id,source.migrated.sdk);
  const host=doc.native[source.target+'/host-release'];
  assert.match(host,/^[a-f0-9]{64}$/);
  console.error('Building the locked host library');
  run(cli,['build-lib','--host-library','--locked','--release','--output','build/libbrownie.so.5'],{cwd:work});
  assert.equal(digest(lock),locked);
  const lib=join(work,'build/libbrownie.so.5');
  console.error('Comparing public ABI and native events');
  const abi=checkABI(root,work,lib);
  const {captureNative,decodeNative,request}=await import('../brownie-baseline/run.mjs');
  const spec=json(join(dir,'parity.json'));
  const input=Buffer.concat(spec.vectors.map(v=>request(v,spec.profiles[v.profile])));
  const probe=join(work,'probe');
  mkdirSync(join(probe,'native-lib'),{recursive:true});
  for(const h of ['brownie_engine_v1.h','brownie_v5.h']) copyFileSync(join(work,'host',h),join(probe,h));
  copyFileSync(lib,join(probe,'native-lib/libbrownie.so.5'));
  const raw=captureNative(probe,'native',input);
  const rows=decodeNative(raw,spec);
  writeFileSync(join(work,'probe.bin'),raw);
  assert.deepEqual(rows,control.rows);
  const report={schema:'fairyc.verification-run/v1',manifest:expected,compiler:manifest.compiler,source,
    node:process.version,gcc:run('gcc',['--version']).toString().split('\n')[0],
    locked,host,artifact:digest(lib),probe:hash(raw),effects:hash(trace),abi,rows};
  const handoff=join(work,'handoff');
  mkdirSync(handoff);
  for(const name of ['effects.json','fairy.lock','events','cells.bin','probe.bin'])
    copyFileSync(join(work,name),join(handoff,name));
  copyFileSync(lib,join(handoff,'libbrownie.so.5'));
  const data=JSON.stringify(report,null,2)+'\n';
  writeFileSync(join(handoff,'verification.json'),data,{flag:'wx'});
  writeFileSync(join(work,'verification.json'),data,{flag:'wx'});
  console.log('Report SHA-256',hash(data));
  console.log(rows.length,'matching native vectors, ABI 5 events and cells verified');
}

if(process.argv[1] && resolve(process.argv[1])===script) {
  assert.equal(process.argv.length,4,'usage: verify.mjs TRUSTED_MANIFEST_SHA256 NEW_WORK');
  await verify(resolve(dirname(script),'../..'),process.argv[2],resolve(process.argv[3]));
}
