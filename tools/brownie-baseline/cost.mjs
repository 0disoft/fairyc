// Offline measurements on locally produced objects. Never infer a Fairy
// function identity from a private symbol's spelling or numeric suffix.
import assert from 'node:assert/strict';
import {readFileSync,copyFileSync} from 'node:fs';
import {execFileSync} from 'node:child_process';
import {join,resolve} from 'node:path';
import {pathToFileURL} from 'node:url';
import {createHash} from 'node:crypto';

const [work,out]=process.argv.slice(2).map(x=>resolve(x));
const read=file=>readFileSync(file);
const hash=file=>createHash('sha256').update(read(file)).digest('hex');
const run=(tool,args)=>execFileSync(tool,args,{cwd:out,encoding:'utf8',maxBuffer:128<<20});
const summarize=ns=>({medianNs:ns.toSorted((a,b)=>a-b)[14],samplesNs:ns});

function inspect(file,build,wasm=false) {
  const tool=wasm?join(process.env.EM_LLVM_ROOT,'llvm-objdump-19'):'objdump';
  const text=run(tool,['-dr',file]);
  const stack=new Map();
  for(const line of (build.stackUsage??'').trim().split('\n')) {
    const [where,bytes,kind]=line.split('\t');
    if(kind) stack.set(where.split(':').at(-1),{bytes:Number(bytes),kind});
  }
  const byName=new Map();
  let current;
  for(const line of text.split('\n')) {
    const header=/^[0-9a-f]+ <(.+)>:$/.exec(line);
    if(header) {
      current={instructionBytes:0,callInstructions:0,trapReferences:0,hostReferences:{}};
      byName.set(header[1],current);
      continue;
    }
    if(!current) continue;
    const op=/^\s*[0-9a-f]+:\s+((?:[0-9a-f]{2}\s+)+)\s*(\S*)/.exec(line);
    if(op) {
      current.instructionBytes+=op[1].trim().split(/\s+/).length;
      if(['call','callq','call_indirect'].includes(op[2])) current.callInstructions++;
    }
    const ref=/R_(?:X86_64_(?:PLT32|PC32)|WASM_FUNCTION_INDEX_LEB)\s+(\w+)/.exec(line)?.[1];
    if(ref==='fy_runtime_trap' || ref==='fy_runtime_trap_at_v0') current.trapReferences++;
    if(ref?.startsWith('bc5_')) current.hostReferences[ref]=(current.hostReferences[ref]??0)+1;
  }
  const functions=build.locations.map(({symbol,...source})=>({...source,
    body:byName.get(symbol)??null,stack:stack.get(symbol)??null}));
  assert.ok(functions.some(f=>f.function.endsWith('::vm::execute') && f.body?.instructionBytes>0));
  return {object:hash(file),bytes:read(file).length,functions};
}

const native={};
const referenceFlags=JSON.parse(read(join(work,"objects/native/fc5.json"))).flags;
assert.equal(referenceFlags.filter(x=>x==="-O2").length,1);
for(const profile of ['native-o0','native']) {
  const dir=join(work,'objects',profile),build=JSON.parse(read(join(dir,'fc5.json')));
  assert.deepEqual(build.flags,referenceFlags.map(x=>profile==="native-o0" && x==="-O2"?"-O0":x));
  const file=join(dir,'fc5.o');
  assert.equal(hash(file),build.object);
  const costs={flags:build.flags,...inspect(file,build)};
  for(const mode of ['plain','counted']) {
    const samples=read(join(out,profile+'-'+mode+'.txt')).toString().trim().split('\n').map(x=>x.split(' ').map(Number));
    assert.equal(samples.length,30);
    costs[mode]={prepare:summarize(samples.map(x=>x[0])),execute:summarize(samples.map(x=>x[1]/10000))};
  }
  native[profile]=costs;
}
const dir=join(work,'web'), build=JSON.parse(read(join(dir,'web-build.json')));
assert.equal(hash(join(dir,"fairyc.mjs")),build.sha256["fairyc.mjs"]);
assert.equal(hash(join(dir,"fairyc.wasm")),build.sha256["fairyc.wasm"]);
const archive='libbrownie_move.a';
assert.equal(hash(join(dir,archive)),build.sha256[archive]);
copyFileSync(join(dir,archive),join(out,archive));
run('emar',['x',archive,'host.o']);
const wasmObject=inspect(join(out,'host.o'),build,true);
const {inspect:load}=await import(pathToFileURL(join(dir,'fairyc.mjs')));
const src=read(join(work,'candidate/web/move_x_v1.brc'));
const web={};
for(const opt of ['-O1','-O2']) {
  const args=[...build.movement.args];
  assert.equal(args[1],'-O1');
  args[1]=opt;
  run('emcc',args);
  const file=join(out,"fairyc.wasm");
  copyFileSync(file,join(out,"link"+opt+".wasm"));
  if(opt==='-O1') assert.equal(hash(file),build.sha256['fairyc.wasm']);
  const {exports:e}=await WebAssembly.instantiate(await load(read(file)));
  e.emscripten_stack_init();
  e.__set_stack_limits(build.stackBytes,16);
  e._initialize();
  const rows=1000, cells=new BigInt64Array(rows*2);
  for(let i=0;i<rows;i++){cells[i*2]=10n;cells[i*2+1]=-3n;}
  const input=new BigInt64Array(e.memory.buffer,e.fairy_inputs(),cells.length);
  const output=new Uint32Array(e.memory.buffer,e.fairy_outputs(),2+6*rows);
  const prepare=[],transfer=[],batch=[],single=[];
  const now=process.hrtime.bigint;
  for(let i=0;i<=30;i++) {
    e.fairy_begin();
    for(const b of src) e.fairy_push(b);
    const t=now(),status=e.fairy_prepare(5),p=now();
    assert.equal(status,0);
    const g=e.fairy_generation();
    const begin=now();
    input.set(cells);
    const copied=now();
    const result=e.fairy_batch(g,rows,5*rows);
    const end=now();
    assert.equal(result,0);
    assert.equal(output[0],rows);
    assert.equal(output[1],5*rows);
    for(let j=0;j<rows;j++) assert.deepEqual([...output.subarray(2+6*j,8+6*j)],[7,0,5,0,0,0]);
    let errors=0;
    const before=now();
    for(let j=0;j<rows;j++) errors|=e.fairy_tick(g,10,-3);
    const after=now();
    assert.equal(errors,0);
    assert.equal(e.fairy_event(0),7);
    assert.equal(e.fairy_event(2),5);
    if(i){prepare.push(Number(p-t));transfer.push(Number(copied-begin));batch.push(Number(end-copied));single.push(Number(after-before));}
  }
  web[opt]={linkArgs:args,bytes:read(file).length,sha256:hash(file),rows,prepare:summarize(prepare),
    copyIntoWasm:summarize(transfer),oneBatch:summarize(batch),individualCalls:summarize(single)};
}
console.log(JSON.stringify({schema:'fairyc.brownie-cost/v1',revision:JSON.parse(read(join(work,"objects/native/fc5.json"))).revision,native,wasmObject,web},null,2));
