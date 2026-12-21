import {batchCapacity} from "./fairyc.mjs";

function check(ok, label) { if (!ok) throw Error(label); }
async function rejects(action, expected) {
    try { await action(); }
    catch (error) {
        if (error.name === expected || error.message.includes(expected)) return;
        throw error;
    }
    throw Error("missing rejection: " + expected);
}

// Same assertions for a direct generation number and a Worker plan object.
export async function verifyBatch(engine, plan) {
    const generation = plan.generation ?? plan;
    const sentinel = 0xa5a5a5a5;
    const storage = new Uint32Array(6 * batchCapacity + 2);
    const output = storage.subarray(1, -1);
    for (const count of [1,100,1000,batchCapacity]) {
        const input = new BigInt64Array(2 * count + 2).subarray(1,-1);
        for (let i=0; i<count; i++) {
            input[i*2] = BigInt(i-500);
            input[i*2+1] = -3n;
        }
        storage.fill(sentinel);
        const r = await engine.batchInto(plan,input,output,count*5);
        check(r.stop==="complete" && r.completed===count && r.generation===generation &&
            r.spent===count*5, "completion");
        for (let i=0; i<count; i++) {
            const x = i-503, k = 6*i;
            check((output[k]|0)===x && (output[k+1]|0)===(x>>31) && output[k+2]===5 &&
                !output[k+3] && !output[k+4] && !output[k+5], "row "+i);
        }
        check(storage[0]===sentinel && storage[1+6*count]===sentinel, "output bounds");
        check(input[0]===-500n && input.at(-1)===-3n, "input modified");
    }
    const rows = new BigInt64Array([10n,-3n,2147483647n,1n,6n,1n]);
    for (const [budget,stop,completed,spent] of [[4,"fuel",0,0],[9,"fuel",1,5],[15,"rule",2,9]]) {
        storage.fill(sentinel);
        const r = await engine.batchInto(plan,rows,output,budget);
        check(r.stop===stop && r.completed===completed && r.spent===spent, "prefix");
        check(output[completed*6]===sentinel, "unexpected suffix write");
        for (let i=0;i<completed;i++) {
            const row = await engine.tick(plan,Number(rows[2*i]),Number(rows[2*i+1]));
            const k = 6*i;
            check((output[k]|0)===row.x && output[k+2]===row.fuel_used &&
                output[k+3]===row.offset && output[k+4]===row.error, "tick parity");
        }
    }
    rows[2] = 1n << 32n;
    storage.fill(sentinel);
    const bad = await engine.batchInto(plan,rows,output,15);
    check(bad.stop==="argument" && bad.completed===1 && bad.spent===5 &&
        output[0]===7 && output[6]===sentinel, "noncanonical input");
    for (const size of [0,3,2*batchCapacity+2])
        await rejects(()=>engine.batchInto(plan,new BigInt64Array(size),output,5),"RangeError");
    await rejects(()=>engine.batchInto(plan,rows,output.subarray(0,17),15),"RangeError");
    await rejects(()=>engine.batchInto(plan,rows,output,2**32),"RangeError");
    await rejects(()=>engine.batchInto(plan,rows,new Uint32Array(rows.buffer),15),"TypeError");
}

export async function verifyBatchCancellation(engine, plan) {
    const input = new BigInt64Array(2 * batchCapacity);
    const output = new Uint32Array(6 * batchCapacity).fill(123);
    const controller = new AbortController();
    const pending = engine.batchInto(plan,input,output,5*batchCapacity,{signal:controller.signal});
    controller.abort();
    await rejects(()=>pending,"AbortError");
    check(output.every(n=>n===123), "aborted output changed");
    const next = await engine.recover();
    await rejects(()=>engine.batchInto(plan,input,output,5),"stale");
    const late = engine.batchInto(next,input,output,5*batchCapacity,{timeoutMs:1});
    const until = performance.now()+5;
    while (performance.now()<until) {}
    await rejects(()=>late,"TimeoutError");
    const restored = await engine.recover();
    check(output.every(n=>n===123), "late output changed");
    const ok = await engine.batchInto(restored,input.subarray(0,2),output,5);
    check(ok.completed===1 && output[6]===123, "recovery");
}
