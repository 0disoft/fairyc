// Reviewed inputs come from the adapter source, never from a completed build.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {join} from 'node:path';

export const hash=data=>createHash('sha256').update(data).digest('hex');
export const read=(root,name)=>readFileSync(join(root,name));
export const json=(root,name)=>JSON.parse(read(root,name));
const source=name=>readFileSync(new URL('../dev/fairyc-brownie/'+name,import.meta.url));
export const pair=JSON.parse(source('pair370.json'));
const base=source('web370.json'),overlay=source('web370-24.json');
assert.equal(hash(base),pair.web21);
assert.equal(hash(overlay),pair.web24);
assert.equal(JSON.parse(overlay).base,pair.web21);
export const web={...JSON.parse(base),...JSON.parse(overlay)};
export const migrated={language:web.language,engine:web.engineSHA256,lock:web.engine['fairy.lock'],sdk:pair.nativeSDK[web.language]};

export function checkNative(build,profile,revision,adapter) {
  assert.ok(['native','reference'].includes(profile));
  const flags=profile==='native'?pair.flags:[...pair.flags,...pair.referenceFlags];
  for(const [key,value] of Object.entries({...migrated,profile,revision,adapter,modified:'false',target:pair.target,flags}))
    assert.deepEqual(build[key],value,key);
  assert.deepEqual(build.imports.map(i=>i.symbol),web.symbols);
}

export const loaderPin='54bc52cef96a1c9778c30694b7076533bb387cee74f039a4795702ed749a765b';

export function checkLoader(build) {
  if(build.review===pair.web24) return;
  assert.equal(build.review,loaderPin);
  const data=source('web370-24-loader.json');
  assert.equal(hash(data),loaderPin);
  const profile=JSON.parse(data);
  assert.equal(profile.overlay,pair.web24);
  for(const m of profile.modules) assert.equal(build.sha256[m.module+'.mjs'],m.sha256);
}

export function checkWeb(build,profile,adapter) {
  checkWebReceipt(build,adapter);
  for(const key of ['language','target','sdk','compiledSDK','engineSHA256','version','emcc','compileFlags','linkFlags','exports'])
    assert.deepEqual(profile[key],web[key],key);
  assert.deepEqual(profile.emission.cImports.map(i=>i.symbol),web.symbols);
  assert.deepEqual(profile.sources,['host.c','abi5_runtime.c','stage0_text_view.c']);
}

export function checkWebReceipt(build,adapter) {
  checkLoader(build);
  for(const [key,value] of Object.entries({adapter,engine:migrated.engine,lock:migrated.lock,
    sdk:web.compiledSDK,memoryBytes:web.memoryBytes,stackBytes:web.stackBytes,inputBytes:web.inputBytes,clock:web.clock}))
    assert.deepEqual(build[key],value,key);
  assert.ok(build.version.startsWith('emcc ') && build.version.split(/\s+/).includes(web.emcc));
  const sources=['host.c','abi5_runtime.c','stage0_text_view.c'];
  assert.deepEqual(build.compile,[...sources,'scalar.c'].map(file=>
    [...web.compileFlags,'-include','brownie_move.h','-c',file,'-o',file.replace(/\.c$/,'.o')]));
  for(const [name,archive,api,src] of [['fairyc','libbrownie_move.a',web.exports,'host'],['scalar','scalar.a',web.scalarExports,'scalar']]) {
    const result=name==='scalar'?build.scalar:build.movement;
    assert.deepEqual(result.imports,[]);
    assert.deepEqual(result.archiveArgs,['rcsD',archive,src+'.o','abi5_runtime.o','stage0_text_view.o']);
    assert.deepEqual(result.args,[archive,...web.compileFlags,...web.linkFlags,'-sINITIAL_MEMORY='+web.memoryBytes,
      '-sSTACK_SIZE='+web.stackBytes,'-sEXPORTED_FUNCTIONS=_'+api.join(',_'),'-o',name+'.wasm']);
  }
}
