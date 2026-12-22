// Execute only the reviewed Brownie 3.70 controls. Never load submitted evidence as code.
import {checkControl} from "./review.mjs";
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {readFileSync,writeFileSync,mkdtempSync,mkdirSync,rmSync,readdirSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {tmpdir} from 'node:os';
import {fileURLToPath} from 'node:url';

const hash=x=>createHash('sha256').update(x).digest('hex');
const revision='b2e7fdd0c3393e1787552c59dcda6bde8f2bd185';
const compiler='2359bd86574a09bbcdf7eb06ede4ccc4f3b08fbf';
const pins={
  'native/receipt.json':'f93e85ef1d6b984101e428e440de45551214ac828609cae14703f43caf2933e2',
  'reference/receipt.json':'ee7bc43f48761452be6551080a9854871ef820ad402e581af92d3cae11d7cf76',
  'web/build.json':'098af5d2ef5fe1b9d15c7c725fa82b72dfec3e35c4f316cce7a7494ddfe953a3',
  'engine/fairy.lock':'d883ac6078c68018eb8af32a10ebb3a67aaed7c9d8ac8576ced7763507dc1b58',
  'native/include/brownie_engine_v1.h':'66b24eb64e9f24ec928c7ad129f90420a8326db2e8c3623eeb7855fe74109300',
  'native/include/brownie_v5.h':'d1789c26f11b5cf283e8e5962901a75dc83a9ef777dfe8eb5ba901ac329e93eb',
};

export function request(v,p) {
  const src=Buffer.from(v.source),sig=Buffer.from(p.signature,'hex');
  const input=v.hex===undefined?Buffer.alloc(8*v.cells.length):Buffer.from(v.hex.repeat(v.repeat??1),'hex');
  v.cells?.forEach((x,i)=>input.writeBigUInt64LE(BigInt.asUintN(64,BigInt(x)),8*i));
  const header=Buffer.alloc(20);
  [src.length,sig.length,input.length,v.fuel,v.input_bytes??input.length].forEach((n,i)=>header.writeUInt32LE(n,4*i));
  return Buffer.concat([header,src,sig,input]);
}

export function native(dir,profile,input,spec) {
  const exe=join(dir,profile);
  execFileSync('cc',['-std=c11','-Wall','-Wextra','-Werror','-I',dir,
    fileURLToPath(new URL('probe.c',import.meta.url)),join(dir,profile+"-lib","libbrownie.so.5"),'-o',exe]);
  const raw=execFileSync(exe,[],{input,timeout:30000,env:{LD_LIBRARY_PATH:join(dir,profile+'-lib')}});
  assert.equal(raw.length,232*spec.vectors.length);
  return spec.vectors.map(({id,profile},i)=>{
    const report=raw.subarray(i*232+104,(i+1)*232);
    const [state,index,status,unknown]=[0,4,8,12].map(n=>report.readUInt32LE(n));
    const spent=report.readBigUInt64LE(16);
    const output=spec.profiles[profile].output;
    const generation_change=i?'replaced':'initial';
    if(state===3) {
      assert.deepEqual([index,status,unknown,spent],[0,4,1,0n]);
      return {id,output,generation_change,outcome:'denied',value:null,error:status,reason:null,
        fuel_used:null,offset:null,completed:0,committed:false};
    }
    const committed=state===0;
    assert.deepEqual([state,index,status,unknown],committed?[0,1,0,0]:[2,0,0,0]);
    const e=raw.subarray(i*232+(committed?0:128));
    const outcome=['return','fail','trap'][e.readUInt32LE(4)];
    assert.ok(outcome && committed===(outcome==='return'));
    assert.equal(e.readBigUInt64LE(24),spent);
    const value=output.startsWith('i')?e.readBigInt64LE(16):e.readBigUInt64LE(16);
    const reason=e.subarray(32,97).toString().split('\0')[0]||null;
    return {id,output,generation_change,outcome,value:committed?String(value):null,error:e.readUInt32LE(8),
      reason,fuel_used:String(spent),offset:e.readUInt32LE(12),completed:1,committed};
  });
}

export async function scalar(loader,bytes,spec) {
  const {load}=await import('data:text/javascript;base64,'+loader.toString('base64'));
  const vm=await load('data:application/wasm;base64,'+bytes.toString('base64'));
  let previous;
  return spec.vectors.map(v=>{
    const profile=spec.profiles[v.profile];
    const plan=vm.prepare(v.source,profile,v.fuel,v.input_bytes);
    assert.equal(plan.status,0,v.id);
    if(previous) {
      assert.notEqual(plan.generation,previous.generation);
      assert.throws(()=>vm.tick(previous,[]),/stale or unapproved/);
    }
    const args=v.hex!==undefined?[Uint8Array.fromHex(v.hex.repeat(v.repeat??1))]:
      profile.params.map(([,kind],i)=>kind==='bool'?v.cells[i]==='1':
        kind.endsWith('64')?BigInt(v.cells[i]):Number(v.cells[i]));
    const {generation,value,fuel_used,...event}=vm.tick(plan,args);
    assert.equal(generation,plan.generation);
    const generation_change=previous?'replaced':'initial';
    previous=plan;
    return {id:v.id,...event,generation_change,value:value===null?null:String(typeof value==='boolean'?+value:value),
      fuel_used:fuel_used===null?null:String(fuel_used),completed:event.outcome==='denied'?0:1,
      committed:event.outcome==='return'};
  });
}

async function record(root,bundle,dir) {
  assert.equal(process.platform+'/'+process.arch,'linux/x64');
  const files={};
  function checked(path,digest) {
    const bytes=readFileSync(join(bundle,path));
    assert.equal(hash(bytes),digest,path);
    files[path]=digest;
    return bytes;
  }
  const git=(...args)=>execFileSync('git',['-C',root,...args]);
  assert.equal(git('rev-parse','HEAD').toString().trim(),revision);
  const source={};
  for(const path of ['toolchain.json','tools/build-abi5.py','tools/abi5/host.c','tools/abi5/reference_clock.c',
    'tools/abi5/platform.h','tools/abi5/lanes.h','tools/web/build.py','tools/web/target.json','tools/web/scalar.c']) {
    source[path]=hash(git('show',revision+':'+path));
    assert.equal(hash(readFileSync(join(root,path))),source[path],path);
  }
  const compilerSHA256=JSON.parse(git('show',revision+':toolchain.json')).platforms['linux/amd64'].sha256;
  assert.equal(hash(readFileSync(join(root,'build/toolchain/fairyc'))),compilerSHA256);
  const web=JSON.parse(checked('web/build.json',pins['web/build.json']));
  assert.equal(web.fairyRevision,compiler);
  assert.equal(web.scalar.hostSHA256,source['tools/web/scalar.c']);
  const names=['fairy.toml',...readdirSync(join(bundle,'engine/src')).sort().map(n=>'src/'+n)];
  const engine=hash(names.map(n=>hash(readFileSync(join(bundle,'engine',n)))+'  '+n+'\n').join(''));
  assert.equal(engine,web.engineSHA256);
  const lock=JSON.parse(checked('engine/fairy.lock',pins['engine/fairy.lock']));
  for(const name of ['brownie_engine_v1.h','brownie_v5.h']) {
    const path='native/include/'+name;
    writeFileSync(join(dir,name),checked(path,pins[path]));
  }
  for(const name of ['native','reference']) {
    const path=name+'/receipt.json';
    const receipt=JSON.parse(checked(path,pins[path]));
    assert.equal(receipt.compilerRevision,compiler);
    assert.ok(lock.packages.some(p=>p.id===lock.root && p.sourceDigest===receipt.sourceDigest));
    if(name==='native') assert.equal(receipt.librarySha256,web.nativeSHA256);
    const dst=join(dir,name+'-lib');
    mkdirSync(dst);
    const lib='libbrownie.so.5';
    writeFileSync(join(dst,lib),checked(name+'/lib/'+lib,receipt.librarySha256));
  }
  const asset=n=>checked('web/'+n,web.sha256[n]);
  const spec=JSON.parse(asset('parity.json'));
  assert.equal(spec.vectors.length,33);
  const input=Buffer.concat(spec.vectors.map(v=>request(v,spec.profiles[v.profile])));
  const rows=native(dir,'native',input,spec);
  const reference=native(dir,'reference',input,spec);
  const wasm=await scalar(asset('scalar.mjs'),asset('scalar.wasm'),spec);
  assert.deepEqual(reference,rows);
  assert.deepEqual(wasm,rows);
  const identity={revision,compiler,compilerSHA256,version:web.brownie,language:web.language,sdk:web.sdk,
    sdkInstance:web.compiledSDK,engine,source,files,costModel:spec.cost_model,
    targets:['x86_64-linux-gnu',web.target],nativeRecipe:source['tools/build-abi5.py'],
    wasmOptions:hash(JSON.stringify([web.compileFlags,web.scalar.args,web.emcc]))};
  return {schema:'fairyc.brownie-control/v1',identity,rows};
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  assert.equal(process.argv.length,5,'usage: node run.mjs BROWNIE_ROOT BUNDLE OUTPUT');
  const dir=mkdtempSync(join(tmpdir(),'fairyc-control-'));
  try {
    const result=await record(process.argv[2],process.argv[3],dir);
    checkControl(result);
    writeFileSync(process.argv[4],JSON.stringify(result,null,2)+'\n',{flag:'wx'});
    console.log(hash(JSON.stringify(result)),result.rows.length);
  } finally { rmSync(dir,{force:true,recursive:true}); }
}
