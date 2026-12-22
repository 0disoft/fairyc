// Serve the generated test directory on loopback, then import this module.
import {load} from './v2/fairyc.mjs';

function check(value, context) {
  if (!value) throw Error(context);
}
function stale(fn) {
  try { fn(); } catch (error) {
    if (error.message === 'stale batch handle') return;
    throw error;
  }
  throw Error('accepted stale handle');
}
async function verify(layout, fn) {
  const path = './wasm32-unknown-emscripten-' + layout + '-' + fn + '/';
  const {createBatch} = await import(path + 'batch.mjs');
  const plan = await (await fetch(new URL(path + 'batch.json',import.meta.url))).json();
  const s = await createBatch(), h = s.handle;
  const other = await createBatch();
  stale(() => other.read(h));
  other.close(other.handle);
  const empty = new Uint8Array();
  check(!s.run(h,0,empty,empty).code && !s.read(h).length,'empty');
  check(s.run(h,65537,empty,empty).code===2,'capacity');
  const shared = new Uint8Array(24);
  check(s.run(h,1,shared.subarray(0,16),shared.subarray(4,4+plan.output.strideBytes)).code===3,'alias');
  const box = fn==='cull', trap = fn==='checked_row';
  for (const n of [1,3,1000,65536]) {
    const a = new Uint8Array(n*plan.input.strideBytes);
    const b = new Uint8Array(n*plan.output.strideBytes);
    const words = box ? new Float32Array(a.buffer) : new Int32Array(a.buffer);
    const result = new Int32Array(b.buffer);
    function at(field,i) {
      return (field.offsetBytes*(layout==='soa'?n:1)+field.stepBytes*i)/4;
    }
    for (let i=0;i<n;i++) {
      const values=box?[[i%2?641:640,10],[650,20]]:[[10+i],[3],[-3],[2]];
      plan.input.fields.forEach((f,j)=>words.set(values[j],at(f,i)));
    }
    check(s.run(h,n,a,b.subarray(1)).code===2,'length');
    check(!s.run(h,n,a,b).code,'valid');
    for (let i=0;i<n;i++) {
      const fields=plan.output.fields;
      check(!result[at(fields[0],i)],'status');
      check(result[at(fields[1],i)]===(box?1-i%2:i+7),'x/visible');
      if (!box) check(result[at(fields[2],i)]===5,'y');
    }
    const previous=b.slice();
    if (n===3) check(s.grow(h),'memory growth');
    b.fill(171);
    const mid=n>>1;
    words[at(plan.input.fields[0],mid)]=2147483647;
    if (!box) words[at(plan.input.fields[2],mid)]=1;
    const failure=s.run(h,n,a,b);
    check(failure.code===(trap?5:4) && failure.row===mid &&
          failure.reason===(trap?2:box?7:6),JSON.stringify(failure));
    check(b.every(v=>v===171),'partial copy');
    check(!s.run(h,0,empty,empty).code,'zero');
    const retained=s.read(h);
    check(retained.length===previous.length && previous.every((v,i)=>v===retained[i]),'partial commit');
  }
  const next=s.restart(h);
  stale(()=>s.read(h));
  check(s.read(next).length===0,'reset');
  s.close(next);
  stale(()=>s.read(next));
}

async function compare(mode,fn) {
  const n=1000, reference=await load();
  const {createBatch}=await import('./wasm32-unknown-emscripten-'+mode+'-'+fn+'/batch.mjs');
  const session=await createBatch();
  const prev=new Int32Array(n*4), out=new Uint8Array(n*12);
  const deltas=[new Int32Array(n*2),new Int32Array(n*2)];
  const packed=[new Uint8Array(n*16),new Uint8Array(n*16)];
  for (let p=0;p<2;p++) {
    const data=new Int32Array(packed[p].buffer);
    for (let i=0;i<n;i++) {
      const x=i%7-3, y=i%5-2;
      deltas[p].set(p?[-x,-y]:[x,y],2*i);
      const row=p?[x,y,-x,-y]:[0,0,x,y];
      for(let j=0;j<4;j++) data[mode==='aos'?i*4+j:j*n+i]=row[j];
    }
  }
  reference.init(prev);
  function old(p) { reference.tickBatch(deltas[p]).copyTo(prev); }
  function fresh(p) { check(!session.run(session.handle,n,packed[p],out).code,'tick'); }
  function sample(f) {
    const start=performance.now();
    for(let i=0;i<1000;i++) f(i%2);
    return Math.round((performance.now()-start)*1000);
  }
  const v2=[], v3=[];
  for(let i=0;i<60;i++) {
    if(i%2) { v2.push(sample(old)); v3.push(sample(fresh)); }
    else { v3.push(sample(fresh)); v2.push(sample(old)); }
  }
  old(0); fresh(0);
  const xy=new Int32Array(out.buffer);
  for(let i=0;i<n;i++) for(let j=0;j<2;j++)
    check(prev[i*4+j]===xy[mode==='aos'?i*3+j+1:(j+1)*n+i],'different positions');
  reference.shutdown();
  session.close(session.handle);
  return {v2:v2.slice(20),v3:v3.slice(20)};
}

export async function run() {
  for (const layout of ['aos','soa'])
    for (const fn of ['move_row','cull','checked_row']) await verify(layout,fn);
  return {browser:navigator.userAgent,aos:await compare('aos','checked_row'),soa:await compare('soa','checked_row'),
    explicitAos:await compare('aos','move_row'),explicitSoa:await compare('soa','move_row')};
}
