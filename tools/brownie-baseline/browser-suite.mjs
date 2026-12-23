import {load} from './scalar.mjs';
import {scalarRows} from './scalar-rows.mjs';
import {EngineWorker} from './client.mjs';
import {createMovement,rule} from './movement.mjs';

function check(ok,label) {
  if(!ok) throw Error(label);
}

async function rejected(call,reason) {
  try { await call; } catch(e) {
    if(reason.test(String(e))) return;
    throw e;
  }
  throw Error('missing rejection '+reason);
}

export async function parity(spec) {
  const worker=new Worker('./scalar-worker.mjs',{type:'module'});
  try {
    const remote=new Promise((resolve,reject)=>{
      worker.onmessage=e=>resolve(e.data);
      worker.onerror=e=>reject(Error(e.message));
      worker.onmessageerror=()=>reject(Error('invalid scalar response'));
    });
    worker.postMessage(spec);
    return {page:scalarRows(await load(),spec),worker:await remote};
  } finally { worker.terminate(); }
}

export async function lifecycle() {
  const engine=new EngineWorker();
  try {
    const limits=await engine.start();
    const plan=await engine.prepare(rule,5);
    check(plan.status===0,'approval');
    const pending=engine.tick(plan,10,-3);
    engine.cancel();
    await rejected(pending,/AbortError/);
    const next=await engine.recover();
    await rejected(engine.tick(plan,10,-3),/stale or unapproved/);
    const ok=await engine.tick(next,10,-3);
    check(ok.x===7 && !ok.error && ok.fuel_used===5,'recovered tick');
    const fail=await engine.tick(next,2147483647,1);
    check(fail.x===2147483647 && fail.error===6 && fail.offset===49 && fail.fuel_used===4,'overflow');
    engine.reset();
    await rejected(engine.recover(),/no approved source/);
    return {limits,ok,fail};
  } finally { engine.close(); }
}

async function boundaries(game) {
  for(const grouped of [false,true]) {
    for(const [initial,ops,budget,stop,completed,spent,expected] of [
      [[2,3,4],[0,0,0],14,'fuel',2,10,[2,3,4]],
      [[2,2147483647,4],[0,0,0],15,'rule',2,9,[2,2147483647,4]],
      [[2,3,4],[0,2,3],15,'complete',3,15,[3,4,3]],
      [[2,3,4],[0,1,0],15,'complete',3,15,[3,2,5]]
    ]) {
      const x=Int32Array.from(initial);
      const r=await game.advance(x,Int32Array.of(1,1,1),Uint8Array.from(ops),budget,{grouped});
      check(r.stop===stop && r.completed===completed && r.spent===spent && x.every((v,i)=>v===expected[i]),stop);
      if(stop==='rule') check(r.index===1 && r.error===6 && r.offset===49,'partial failure');
    }
  }
}

export async function measure(mode,pairs) {
  const game=await createMovement({worker:mode!=='direct',singleWorker:mode==='single'});
  try {
    await boundaries(game);
    const samples=[];
    for(const n of [1,100,1000]) {
      const x=new Int32Array(n),delta=new Int32Array(n).fill(1),ops=new Uint8Array(n);
      // Amortize timer quantization for short operations. Include Worker transport.
      const repeats=mode==='direct'?(n===1?500:n===100?20:3):n===1?20:1;
      async function sample(grouped) {
        x.fill(0);
        const start=performance.now();
        let r;
        for(let i=0;i<repeats;i++) r=await game.advance(x,delta,ops,5*n,{grouped});
        const us=(performance.now()-start)*1000/repeats;
        check(r.stop==='complete' && r.completed===n && r.spent===5*n &&
          r.calls===(grouped?1:n) && x.every(v=>v===repeats),'movement mismatch');
        return us;
      }
      for(let i=-4;i<pairs;i++) {
        const first=i%2!==0;
        const a=await sample(first),b=await sample(!first);
        if(i>=0) samples.push({n,repeats,groupedFirst:first,serial:first?b:a,grouped:first?a:b});
      }
    }
    return samples;
  } finally { game.close(); }
}

// Replay the three previous Chrome outliers with fresh plans for each side.
export async function typed(side,scenario,grants) {
  const {TypedWorker,TypedPlanSession}=await import('./'+side+'/typed-client.mjs');
  const session=scenario!=='bytes100';
  const binary=scenario!=='alternate1';
  const n=session?(binary?4096:1):100;
  const cap=binary?99:5;
  const key=binary?'ledger':'move_x_v1';
  const rows=Array.from({length:n},()=>binary?[Uint8Array.of(70,66,1,1,1,2,0,3,144)]:[10,3]);
  const steps=rows.map(args=>({key,args,cap}));
  const options={tickFuel:BigInt(n*cap),tickTimeoutMs:60000};
  const worker=session?new TypedPlanSession():new TypedWorker();
  try {
    const plan=session?await worker.prepare({generation:1,plans:[key,'damage_v1'].map(key=>({key,bundle:grants[key]}))})
      :await worker.prepare(grants[key]);
    const batch={...options,batch:true};
    const samples=[];
    for(let i=0;i<=100;i++) {
      const start=performance.now();
      const result=session?await worker.tick(plan,steps,options):await worker.tickMany(plan,rows,batch);
      const elapsed=performance.now()-start;
      const fuel=binary?98:5;
      check(result.committed && result.events.length===n && result.spent===BigInt(fuel*n) &&
        result.events.every(e=>e.outcome==='return' && e.value===(binary?1536n:13) && e.fuel_used===fuel),scenario);
      if(i) samples.push(elapsed);
    }
    return samples;
  } finally { worker.close(); }
}
