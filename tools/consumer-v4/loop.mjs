import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {cpSync,mkdirSync,readFileSync as read,writeFileSync as write} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {scenario} from './scenario.mjs';

const root=fileURLToPath(new URL('../../',import.meta.url));
const sha=data=>createHash('sha256').update(data).digest('hex');
const hash=file=>sha(read(file));
const win=process.platform==='win32';
const target=win?'x86_64-windows-msvc':'x86_64-linux-gnu';
const env=process.env;
const run=(cwd,cmd,...args)=>execFileSync(cmd,args,{cwd,encoding:'utf8',timeout:120000});

export function checkSDK(sdk,digest,platform=target) {
  const bytes=read(join(sdk,'receipt.json'));
  assert.equal(sha(bytes),digest,'native receipt pin');
  const meta=JSON.parse(bytes);
  assert.equal(meta.version,'3.70.0');
  assert.equal(meta.target,platform);
  assert.equal(meta.profile,'native');
  assert.equal(meta.abiRevision,5);
  const lib=join(sdk,platform==='x86_64-windows-msvc'?'bin/brownie.dll':'lib/libbrownie.so.5');
  assert.equal(hash(lib),meta.librarySha256,'native library pin');
  return {lib,meta};
}

function build(out) {
  assert.equal(process.arch,'x64');
  assert(win || process.platform==='linux');
  const sdk=resolve(env.BROWNIE_NATIVE);
  const {lib,meta}=checkSDK(sdk,env.BROWNIE_NATIVE_SHA256);
  const dawn=resolve(env.DAWN),fc=resolve(env.FAIRYC);
  mkdirSync(out);
  for(const name of ['batch','webgpu_submit']) {
    const dir=join(out,name);
    cpSync(join(root,'examples',name),dir,{recursive:true});
    run(dir,fc,'lock');
    if(name==='batch') {
      run(dir,fc,'experimental','emit-batch','--locked','--target',target,'--layout','aos',
        ...(win?[]:['--workers','2']),'--export','main::move_row');
      const zip=join(dir,'build/batch',target+(win?'-aos.zip':'-aos-w2.zip'));
      if(win) run(out,'tar.exe','-xf',zip);
      else run(out,'unzip','-q',zip);
    } else {
      run(dir,fc,'experimental','emit-webgpu','--locked');
      cpSync(join(dir,'build/webgpu/scene.bin'),join(out,'scene.bin'));
      write(join(out,'scene.wgsl'),Buffer.concat([read(join(root,'examples/webgpu_move_x/sprite.wgsl')),read(join(dir,'bindings.wgsl'))]));
    }
  }
  const {rule,moves,budget,vertical,invalid}=scenario;
  write(join(out,'scenario.h'),[
    'static const char rule[]='+JSON.stringify(rule)+';',
    'static const int32_t moves[3][4]={'+moves.map(r=>'{'+r+'}').join(',')+'};',
    'static const uint32_t budget='+budget+';',
    'static const int32_t vertical[3]={'+vertical+'},invalid[8]={'+invalid+'};',''
  ].join('\n'));
  const source=join(root,'tools/consumer-v4/game.c');
  const exe=join(out,win?'game.exe':'game');
  if(win) {
    cpSync(lib,join(out,'brownie.dll'));
    for(const file of ['dxcompiler.dll','dxil.dll']) cpSync(join(env.DXC_BIN,file),join(out,file));
    run(out,'cl.exe','/nologo','/std:c11','/O2','/MD','/I.','/I'+join(sdk,'include'),'/I'+join(dawn,'include'),
      source,'batch.c','/Fe:game.exe','/link',join(sdk,'lib/brownie.lib'),join(dawn,'lib/webgpu_dawn.lib'),
      'user32.lib','onecore_apiset.lib','dxguid.lib','d3d12.lib','dxgi.lib');
  } else {
    cpSync(lib,join(out,'libbrownie.so.5'));
    run(out,'cc','-O2','-std=c11','-Wall','-Werror','-DFY_X11','-I.','-I'+join(sdk,'include'),'-I'+join(dawn,'include'),
      source,'batch.c','./libbrownie.so.5','-Wl,-rpath,$ORIGIN',join(dawn,'lib64/libwebgpu_dawn.a'),
      '-l:libX11.so.6','-l:libstdc++.so.6','-ldl','-lm','-pthread','-o',exe);
  }
  const log=execFileSync(exe,["--verify"],{cwd:out,encoding:"utf8",timeout:120000,
    env:win?env:{...env,LD_LIBRARY_PATH:out}});
  write(join(out,'game.log'),log);
  const records=name=>log.split(/\r?\n/).filter(line=>line.startsWith(name+' ')).map(line=>JSON.parse(line.slice(name.length+1)));
  const draws=records('draw'), failures=records('rollback');
  assert.equal(draws.length,2);
  assert.equal(failures.length,1);
  for(const [i,d] of draws.entries()) {
    const pixels=read(join(out,i?'second.rgba':'first.rgba'));
    assert.equal(pixels.length,16384);
    const x=10+scenario.moves[i][2];
    assert.deepEqual(d.rows,[0,x,20,0,40,10]);
    for(let j=0;j<4096;j++) {
      const col=j%64,y=j>>6;
      const hit=(col>=x && col<x+8 && y>=20 && y<28)||(col>=40 && col<45 && y>=10 && y<17);
      assert.equal(pixels.readUInt32LE(j*4),hit?0xff00ff00:0xff000000,'pixel '+j);
    }
    d.hash=sha(pixels);
  }
  const report={schema:'fairyc.native-game/v1',sdk:meta,receipt:env.BROWNIE_NATIVE_SHA256,
    render:win?'Win32 D3D12 BGRA8':'X11 Vulkan BGRA8',frame:win?'serial batch':'two-worker frame',
    compiler:hash(fc),binary:hash(exe),scenario:sha(JSON.stringify(scenario)),draws,rollback:failures[0]};
  write(join(out,'native.json'),JSON.stringify(report,null,2)+'\n');
  console.log(log);
}


export function compare(native,web) {
  assert.equal(native.schema,'fairyc.native-game/v1');
  assert.equal(native.sdk.version,'3.70.0');
  assert.equal(native.sdk.abiRevision,5);
  assert.equal(web.brownie,native.sdk.version);
  if(native.sdk.target==='x86_64-linux-gnu') {
    assert.match(native.sdk.librarySha256,/^[a-f0-9]{64}$/);
    assert.equal(web.nativeSHA256,native.sdk.librarySha256);
    assert.equal(web.revision,native.sdk.compilerRevision);
  } else assert.equal(native.sdk.target,'x86_64-windows-msvc');
  assert.equal(native.scenario,sha(JSON.stringify(scenario)));
  assert.equal(web.scenario,native.scenario);
  assert.equal(native.draws.length,2);
  for(const [i,d] of native.draws.entries()) {
    const delta=scenario.moves[i][2];
    assert.match(d.hash,/^[a-f0-9]{64}$/);
    assert.deepEqual(d,{delta,x:10+delta,rows:[0,10+delta,20,0,40,10],fuel:10,hash:d.hash});
  }
  assert.deepEqual(native.rollback,{positions:[10,2147483647],fuel:9,row:1,error:6,offset:49,
    frame:[4,1,6],rows:native.draws[1].rows});
  assert.deepEqual(native.draws,web.draws);
  assert.deepEqual(native.rollback,web.rollback);
  return {schema:'fairyc.game-comparison/v1',scenario:native.scenario,
    native:native.render,web:web.render,draws:native.draws,rollback:native.rollback};
}

if(process.argv[1]===fileURLToPath(import.meta.url)) {
  const [out,webFile]=process.argv.slice(2);
  if(!webFile) build(resolve(out));
  else {
    const native=JSON.parse(read(join(out,'native.json')));
    const web=JSON.parse(read(webFile));
    assert.equal(hash(join(out,'first.rgba')),native.draws[0].hash);
    assert.equal(hash(join(out,'second.rgba')),native.draws[1].hash);
    assert.equal(hash(join(out,native.sdk.target==='x86_64-linux-gnu'?'game':'game.exe')),native.binary);
    console.log(JSON.stringify(compare(native,web),null,2));
  }
}
