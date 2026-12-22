// Run from a hash-checked portable Windows kit, never from a checkout.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {cpSync, mkdirSync, readFileSync, writeFileSync, rmSync} from 'node:fs';
import {cpus,release} from 'node:os';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {kitIdentity} from './decision.mjs';

assert.equal(process.platform,'win32');
assert.equal(process.arch,'x64');
const root=fileURLToPath(new URL('../../',import.meta.url));
const candidate=kitIdentity(root);
assert.ok(candidate.platforms['win32/x64']);
const out=resolve(process.argv[2]);
mkdirSync(out);
const fc=join(root,'bin/fairyc.exe');
const env={...process.env,FAIRYC:fc,FAIRYC_LSP:join(root,'bin/fairyc-lsp.exe')};
const hash=file=>createHash('sha256').update(readFileSync(file)).digest('hex');
function run(cwd,cmd,args,allowMissingAdapter=false) {
  const p=spawnSync(cmd,args,{cwd,env,encoding:'utf8',timeout:120000,windowsHide:true});
  if(allowMissingAdapter && p.status===77) return null;
  if(p.error || p.status!==0) throw Error([cmd,p.error||p.signal||p.status,p.stdout,p.stderr].join('\n').slice(-4096));
  return p.stdout;
}
assert.equal(run(out,fc,['--version']).replaceAll('\r\n','\n'),candidate.version);
const lanes={};
const report={schema:'fairyc.windows-consumer/v1',candidate,host:{platform:'win32/x64',cpu:cpus()[0].model,
  release:release(),node:process.version},lanes};
function lane(key,fn) {
  try {
    const evidence=fn();
    lanes[key]=evidence.unavailable?{status:'not-run',reason:evidence.unavailable}:{status:'passed',evidence};
  } catch(error) {
    lanes[key]={status:'failed',reason:error.message};
    process.exitCode=1;
  }
  console.log(key,lanes[key].status,lanes[key].reason||'');
  writeFileSync(join(out,'report.json'),JSON.stringify(report,null,2)+'\n');
}
function project(name) {
  const dir=join(out,name);
  cpSync(join(root,'examples',name),dir,{recursive:true});
  run(dir,fc,['lock']);
  return dir;
}
lane('diagnostics',()=>{
  const raw=run(out,process.execPath,[join(root,'tools/consumer-v4/diagnostics.mjs')]);
  const cases=raw.trim().split('\n').map(x=>JSON.parse(x));
  assert.equal(cases.length,8);
  return cases;
});
lane('msvc',()=>{
  const dir=project('batch'),cases=[];
  for(const fn of ['move_row','checked_row','cull']) for(const layout of ['aos','soa']) {
    const target='x86_64-windows-msvc';
    run(dir,fc,['experimental','emit-batch','--target',target,'--locked','--layout',layout,'--export','main::'+fn]);
    const work=join(dir,fn+'-'+layout);
    mkdirSync(work);
    run(work,'tar.exe',['-xf',join(dir,'build/batch',target+'-'+layout+'.zip')]);
    run(work,'cl.exe',['/nologo','/std:c11','/O2','/W3','/I.','/DSOA='+Number(layout==='soa'),
      '/DTRAP='+Number(fn==='checked_row'),'/DCULL='+Number(fn==='cull'),join(dir,'native.c'),'batch.c','/Fe:verify.exe']);
    run(work,join(work,'verify.exe'),[]);
    cases.push({fn,layout,program:hash(join(work,'verify.exe')),plan:hash(join(work,'batch.json'))});
  }
  return cases;
});
function scene(name) {
  const dir=join(out,name);
  cpSync(join(root,'examples/webgpu_submit'),dir,{recursive:true});
  run(dir,fc,['lock']);
  run(dir,fc,['experimental','emit-webgpu','--locked']);
  const work=join(dir,'build/webgpu');
  writeFileSync(join(work,'scene.wgsl'),Buffer.concat([readFileSync(join(root,'examples/webgpu_move_x/sprite.wgsl')),
    readFileSync(join(dir,'bindings.wgsl'))]));
  return {dir,work};
}
lane('browser',()=>{
  const {dir,work}=scene('browser');
  const result=JSON.parse(run(work,process.execPath,[join(dir,'check.cjs'),'--independent']));
  if(result.unavailable) return {unavailable:'Chrome has no WebGPU adapter'};
  return {...result,hardware:result.isFallbackAdapter===false && !!result.vendor};
});
lane('d3d12',()=>{
  if(!env.DAWN) return {unavailable:'Dawn SDK required'};
  const {dir,work}=scene('d3d12');
  const lib=join(env.DAWN,'lib/webgpu_dawn.lib');
  run(work,'cl.exe',['/nologo','/O2','/std:c11','/MD','/DFY_CONSUMER_PROBE','/I'+join(env.DAWN,'include'),
    join(dir,'dawn.c'),'/Fe:render.exe','/link',lib,'user32.lib','onecore_apiset.lib','dxguid.lib','d3d12.lib','dxgi.lib']);
  const dxc=env.DXC_BIN || (env.WindowsSdkVerBinPath && join(env.WindowsSdkVerBinPath,"x64"));
  assert.ok(dxc,"Set DXC_BIN to the x64 DirectX Shader Compiler directory");
  const libraries=["dxcompiler.dll","dxil.dll"];
  const shaders={};
  let log;
  try {
    for(const name of libraries) {
      cpSync(join(dxc,name),join(work,name));
      shaders[name]=hash(join(work,name));
    }
    log=run(work,join(work,"render.exe"),[],true);
  } finally {
    for(const name of libraries) rmSync(join(work,name),{force:true});
  }
  if(log===null) return {unavailable:'D3D12 adapter unavailable'};
  const digest=hash(join(work,'native.rgba'));
  assert.equal(digest,'f8cdc9e02e2c5f2b3333b13f3d1a43cfa71cdf2e32e86d18b19ebc19a2c6d8d4');
  return {log,digest,shaders,dawn:hash(lib),hardware:!log.includes('software adapter') && !log.includes('Microsoft Basic Render Driver')};
});
