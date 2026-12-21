import {verifyMovement} from "./verify-movement.mjs";
import {verifyBatch, verifyBatchCancellation} from "./verify-batch.mjs";
import {EngineWorker} from "./client.mjs";
import {rule, cellCases} from "./verify.mjs";

function check(ok, label) { if (!ok) throw Error(label); }
async function rejects(task, expected) {
    try { await task; }
    catch (err) {
        if (err.name === expected || err.message === expected) return;
        throw err;
    }
    throw Error("expected " + expected);
}

export async function verifyWorker() {
    await verifyMovement(true);
    const a = new EngineWorker(), b = new EngineWorker();
    try {
        const [limits] = await Promise.all([a.start(), b.start()]);
        const record = await (await fetch("./build.json")).json();
        check(limits.memoryBytes === record.memoryBytes && limits.stackBytes === record.stackBytes, "limits");
        const sub = rule.replace("x + dx","x - dx");
        const [addPlan, subPlan] = await Promise.all([a.prepare(rule,5), b.prepare(sub,5)]);
        check(addPlan.bound === 5 && subPlan.bound === 5, "Fuel proof");
        await rejects(a.tick(subPlan,10,-3), "stale or unapproved plan");
        await verifyBatch(a, addPlan);
        const move = await a.tick(addPlan,10,-3);
        check(move.x === 7 && move.fuel_used === 5, "move");
        const trap = await a.tick(addPlan,2147483647,1);
        check(trap.x === 2147483647 && trap.error === 6 && trap.offset === 49 && trap.fuel_used === 4, "overflow");
        check((await a.prepare(sub,4)).status === 4 && a.plan === addPlan, "retain approval");
        const abort = new AbortController();
        const pending = a.tick(addPlan,7,-3,{signal:abort.signal});
        const busy = rejects(a.tick(addPlan,7,-3), "busy");
        abort.abort();
        await Promise.all([busy, rejects(pending,"AbortError")]);
        check(!a.plan && !a.limits, "discard after abort");
        check((await b.tick(subPlan,10,-3)).x === 13, "isolated session");
        const restored = await a.recover();
        check(restored.generation === addPlan.generation && restored !== addPlan, "renewed plan");
        await rejects(a.tick(addPlan,7,-3), "stale or unapproved plan");
        check((await a.tick(restored,7,-3)).x === 4, "recover trusted source");
        await rejects(a.tick(restored,0,1,{timeoutMs:0}), "RangeError");
        // Hold the event loop beyond the deadline even if the reply arrives first.
        const late = a.tick(restored,4,-3,{timeoutMs:1});
        const until = performance.now() + 5;
        while (performance.now() < until) {}
        await rejects(late, "TimeoutError");
        check(!a.plan, "timeout discarded plan");
        await a.recover();
        for (const n of cellCases) check(await a.roundtrip(n) === n, "64-bit transport");
        const cancelled = a.prepare(sub,5);
        a.cancel();
        await rejects(cancelled,"AbortError");
        check((await a.tick(await a.recover(),10,-3)).x === 7, "cancelled preparation not restored");
        a.reset();
        await rejects(a.recover(),"no approved source");
        await a.start();
        await rejects(a.tick(restored,7,-3),"stale or unapproved plan");
        const closing = a.prepare(rule,5);
        a.close();
        await rejects(closing,"AbortError");
        await rejects(a.start(),"closed");
        check((await b.tick(subPlan,10,-3)).x === 13, "independent close");
        const fresh = await b.prepare(rule,5);
        await verifyBatchCancellation(b, fresh);
        return {limits, move, trap, recovery:"passed"};
    } finally {
        a.close();
        b.close();
    }
}
