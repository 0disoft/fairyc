// Consume only the unpacked kit. Host tools and SDKs are external inputs.
import {createHash} from 'node:crypto';
import {spawnSync} from 'node:child_process';
import {readFileSync as read,writeFileSync as write,mkdirSync,readdirSync} from 'node:fs';
import {cpus,platform,release,arch} from 'node:os';
import {resolve,join} from 'node:path';
import {fileURLToPath} from 'node:url';

const kit=fileURLToPath(new URL('../../', import.meta.url));
const tools=join(kit,'tools/consumer-v4');
const out=resolve(process.argv[2] || '');
if(!process.argv[2] || out.startsWith(kit)) throw Error('provide a fresh output directory outside the kit');
mkdirSync(out);
const fc=join(kit,'bin/fairyc');
process.env.FAIRYC=fc;
const hash=file=>createHash('sha256').update(read(file)).digest('hex');
function run(command,args,cwd=kit,timeout=180000) {
  const p=spawnSync(command,args,{cwd,encoding:'utf8',timeout,maxBuffer:8<<20});
  if(p.error || p.status!==0) throw Error([command,p.error||p.signal||p.status,p.stderr,p.stdout].join('\n').slice(-4096));
  return p.stdout;
}
run('sha256sum',['--strict','--check','SHA256SUMS']);
const version=run(fc,['--version']);
const commit=read(join(kit,'REVISION'),'utf8').trim();
if(!/^[a-f0-9]{40}$/.test(commit) || !version.includes('revision: '+commit+'\n') ||
   !version.includes('modified: false\n')) throw Error('revision mismatch');
const lanes={};
const report={schema:'fairyc.consumer/v1',commit,version,manifest:hash(join(kit,'SHA256SUMS')),
  host:{platform:platform(),release:release(),arch:arch(),cpu:cpus()[0].model,node:process.version},
  binaries:Object.fromEntries(['fairyc','fairyc-lsp','probe'].map(x=>[x,hash(join(kit,'bin',x))])),
  lanes,decision:'experimental'};
function lane(name,missing,fn) {
  const start=Date.now();
  if(missing) lanes[name]={status:'not-run',reason:missing};
  else try {
    const evidence=fn();
    lanes[name]={status:'passed',elapsedMs:Date.now()-start,evidence};
  } catch(e) {
    lanes[name]={status:'failed',reason:e.message};
    process.exitCode=1;
  }
  console.log(name,lanes[name].status,lanes[name].reason||'');
  write(join(out,'report.json'),JSON.stringify(report,null,2)+'\n');
}
const env=process.env;
const script=name=>join(tools,name);
const web=join(out,'web');
lane('diagnostics',null,()=>{
  const data=run(process.execPath,[script('diagnostics.mjs')],out);
  write(join(out,'diagnostics.jsonl'),data);
  return data.trim().split('\n').map(s=>JSON.parse(s));
});
lane('linuxPool',null,()=>({cc:run('cc',['--version']).split('\n')[0],log:run('sh',[script('pool.sh'),join(out,'pool')])}));
lane('chrome',!env.BROWNIE || !env.BROWNIE_SHA256 ? 'external Brownie SDK and digest required' :
  !env.DISPLAY && !env.WAYLAND_DISPLAY ? 'windowed session required' : null,()=>{
  run('sh',[script('game.sh'),web]);
  const info=JSON.parse(run(process.execPath,[script('browser.cjs')],web));
  return {...info,emcc:run('emcc',['--version']).split('\n')[0],packet:hash(join(web,'committed.bin')),
    screenshot:hash(join(web,'canvas.png'))};
});
lane('dawnReplay',!env.DAWN?'Dawn SDK required':lanes.chrome.status!=='passed'?'missing committed browser packet':null,()=>{
  const dir=join(out,'native');
  const log=run('sh',[script('native.sh'),dir,web]);
  const pixels=hash(join(dir,'native.rgba'));
  if(pixels!==lanes.chrome.evidence.draws.at(-1).hash) throw Error('readback mismatch');
  return {log,pixels,packet:hash(join(dir,'scene.bin')),binary:hash(join(dir,'render')),
    dawn:hash(join(env.DAWN,'lib64/libwebgpu_dawn.a')),cc:run('cc',['--version']).split('\n')[0]};
});
for(const name of ['poll','timer']) {
  lane(name,!env.OPENSBI?'OpenSBI required':null,()=>JSON.parse(run(join(kit,'bin/probe'),
    name==='timer'?['--timer-irq']:[],kit,600000)));
}
for(const [name,example,emulator,firmware] of [
  ['sv39','sv39','qemu-system-riscv64',env.OPENSBI],
  ['longMode','x86_64_kernel','qemu-system-x86_64',env.BIOS]]) {
  lane(name,!firmware || (name==='longMode' && !env.LIMINE)?'explicit board firmware required':null,()=>{
    const dir=join(out,name);
    const log=run('sh',['examples/'+example+'/verify.sh',dir]);
    const files=readdirSync(dir).filter(f=>/^(development|release)\.(elf|iso|trace|log|faults)$/.test(f));
    return {log,firmware:hash(firmware),qemu:run(emulator,['--version']).split('\n')[0],
      files:Object.fromEntries(files.map(f=>[f,hash(join(dir,f))]))};
  });
}
lane('physicalBoard','QEMU traces cannot qualify physical IRQ or exception handling');
lane('independentOperator','requires a separate developer and their own recording');
lane('agent','requires independent model trials and hidden cases');
lane('windows','Linux kit only');
