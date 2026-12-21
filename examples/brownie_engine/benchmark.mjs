import {EngineWorker} from "./client.mjs";
import {load} from "./fairyc.mjs";
import {createMovement, rule} from "./movement.mjs";

function summary(samples) {
    samples.sort((a,b)=>a-b);
    const rank = p => samples[Math.ceil(samples.length*p)-1];
    return {p50:rank(0.50), p95:rank(0.95)};
}

// Measure a complete independent set including JS staging and any Worker copies.
// Timing blocks amortize the clock resolution. No result selects a default.
export async function benchmark(worker = false) {
    const engine = worker ? new EngineWorker() : await load();
    const results = [];
    try {
        if (worker) await engine.start();
        const approved = await engine.prepare(rule,5);
        if (approved.status || approved.bound!==5) throw Error("approval");
        const plan = worker ? approved : approved.generation;
        for (const count of [1,100,1000]) {
            const input = new BigInt64Array(2*count);
            const output = new Uint32Array(6*count);
            const reference = new Uint32Array(output.length);
            for (let i=0; i<count; i++) {
                input[2*i] = BigInt(i);
                input[2*i+1] = -3n;
            }
            const repeats = Math.ceil((worker ? 1000 : 20000)/count);
            const samples = [[],[]];
            for (let pair=-4; pair<36; pair++) {
                for (let k=0; k<2; k++) {
                    const grouped = (pair+k)&1;
                    const start = performance.now();
                    for (let j=0; j<repeats; j++) {
                        if (grouped) {
                            const call = engine.batchInto(plan,input,output,count*5);
                            const r = worker ? await call : call;
                            if (r.stop!=="complete" || r.spent!==5*count) throw Error("incomplete");
                        } else {
                            for (let i=0; i<count; i++) {
                                const call = engine.tick(plan,Number(input[i*2]),Number(input[i*2+1]));
                                const r = worker ? await call : call;
                                const pos = i*6;
                                reference[pos] = r.x;
                                reference[pos+1] = r.x >> 31;
                                reference[pos+2] = r.fuel_used;
                                reference[pos+3] = r.offset;
                                reference[pos+4] = r.error;
                                reference[pos+5] = 0;
                            }
                        }
                    }
                    if (pair>=0) samples[grouped].push((performance.now()-start)*1000/repeats);
                }
                if (!reference.every((value,i)=>value===output[i])) throw Error("event mismatch");
            }
            results.push({count,repeats,pairs:36,unit:"us",tick:summary(samples[0]),batch:summary(samples[1])});
        }
    } finally { if (worker) engine.close(); }
    return results;
}

export async function benchmarkMovement(worker=false) {
    const game = await createMovement({worker});
    const results = [];
    try {
        for (const count of [1,100,1000]) for (const scenario of ["same","alternating","dependent","failure"]) {
            const alternating = scenario === "alternating", dependent = scenario === "dependent";
            if (count === 1 && (alternating || dependent)) continue;
            const modes = Uint8Array.from({length:count}, (_,i)=>alternating ? i%2 : dependent && i ? 2 : 0);
            const delta = new Int32Array(count).fill(-3);
            const state = [new Int32Array(count).fill(10), new Int32Array(count).fill(10)];
            const failure = scenario === "failure", index = Math.floor(count/2);
            if (failure) for (const x of state) x[index] = -2147483648;
            const repeats = Math.ceil((worker ? 1000 : 20000)/count);
            const samples = [[],[]];
            for (let pair=-4; pair<36; pair++) {
                for (let k=0; k<2; k++) {
                    const key = (pair+k)&1, options = {grouped:!!key, tickTimeoutMs:60000};
                    const calls = failure ? (key && index ? 2 : index+1) :
                        key && !alternating && !dependent ? 1 : count;
                    const start = performance.now();
                    for (let j=0; j<repeats; j++) {
                        const r = await game.advance(state[key],delta,modes,count*5,options);
                        if (r.calls !== calls || (failure ?
                            r.stop !== "rule" || r.completed !== index+1 || r.index !== index ||
                            r.spent !== index*5+4 || r.error !== 6 || r.offset !== 49 :
                            r.stop !== "complete" || r.completed !== count || r.spent !== count*5))
                            throw Error("unexpected movement dispatch: " + scenario);
                    }
                    if (pair>=0) samples[key].push((performance.now()-start)*1000/repeats);
                }
                if (!state[0].every((value,i)=>value===state[1][i] &&
                    (!failure || value===(i===index ? -2147483648 : 10)))) throw Error("position mismatch");
            }
            results.push({count,scenario,alternating,repeats,pairs:36,unit:"us",
                sequential:summary(samples[0]),grouped:summary(samples[1])});
        }
        return results;
    } finally { game.close(); }
}
