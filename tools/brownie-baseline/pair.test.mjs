import {test} from 'node:test';
import assert from 'node:assert/strict';
import {checkNative,checkWeb,migrated,pair,web} from './pair.mjs';

const imports=web.symbols.map(symbol=>({symbol}));
test('native receipts distinguish reference, target, compiler and SDK',()=>{
  const build={...migrated,target:pair.target,revision:'current',adapter:'adapter',modified:'false',
    profile:'native',flags:pair.flags,imports};
  const run=b=>checkNative(b,'native','current','adapter');
  run(build);
  for(const change of [{profile:'reference'},{revision:'old'},{adapter:'other'},{modified:'true'},
    {target:web.target},{sdk:web.compiledSDK},{lock:'changed'},{flags:[...pair.flags,'-O3']},
    {imports:imports.slice(1)},{language:21}]) assert.throws(()=>run({...build,...change}));
  assert.throws(()=>checkNative({...build,profile:'reference'},'reference','current','adapter'));
});

test('web pair rejects wrong target options, memory and host symbols',()=>{
  const build={adapter:'current',review:pair.web24,engine:migrated.engine,lock:migrated.lock,
    sdk:web.compiledSDK,version:'emcc '+web.emcc,clock:web.clock,memoryBytes:web.memoryBytes,
    stackBytes:web.stackBytes,inputBytes:web.inputBytes};
  const sources=['host.c','abi5_runtime.c','stage0_text_view.c'];
  const profile={...web,sources,emission:{cImports:imports}};
  build.compile=[...sources,'scalar.c'].map(f=>[...web.compileFlags,'-include','brownie_move.h','-c',f,'-o',f.replace('.c','.o')]);
  for(const [key,name,archive,src,api] of [['movement','fairyc','libbrownie_move.a','host.o',web.exports],
    ['scalar','scalar','scalar.a','scalar.o',web.scalarExports]]) {
    build[key]={imports:[],archiveArgs:['rcsD',archive,src,'abi5_runtime.o','stage0_text_view.o'],
      args:[archive,...web.compileFlags,...web.linkFlags,'-sINITIAL_MEMORY='+web.memoryBytes,'-sSTACK_SIZE='+web.stackBytes,
        '-sEXPORTED_FUNCTIONS=_'+api.join(',_'),'-o',name+'.wasm']};
  }
  checkWeb(build,profile,'current');
  for(const change of [{review:pair.web21},{sdk:migrated.sdk},{version:'emcc 1'},{compile:[]},
    {memoryBytes:1},{stackBytes:2},{scalar:{...build.scalar,imports:['host']}},{movement:{...build.movement,args:[]}}])
    assert.throws(()=>checkWeb({...build,...change},profile,'current'));
  for(const change of [{target:pair.target},{language:21},{emission:{cImports:[]}}])
    assert.throws(()=>checkWeb(build,{...profile,...change},'current'));
});

import {checkLoader,loaderPin} from './pair.mjs';
test('generated loader review binds each public module to its own approved bytes',()=>{
  const sha256={'fairyc.mjs':'872a70eb940a354865b45468e5e9039fc7b8e56214cba9f829e9a1e74867667c',
    'scalar.mjs':'0239f76e910522d4ef307c208719e75f54dbb38a7a58c9b8ec5bda3ae4c6b4a0'};
  checkLoader({review:loaderPin,sha256});
  for(const file of Object.keys(sha256))
    assert.throws(()=>checkLoader({review:loaderPin,sha256:{...sha256,[file]:'changed'}}));
  assert.throws(()=>checkLoader({review:'unknown',sha256}));
});
