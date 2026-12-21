import {createMovement} from "./movement.mjs";

function check(ok, label) { if (!ok) throw Error("movement: " + label); }
export async function verifyMovement(worker, url) {
    const game = await createMovement({worker,url});
    try {
        await verifyRows(game);
        for (const grouped of [false,true]) {
            const options = {grouped};
            const x = new Int32Array([10,-10,7,9,0,1,5]);
            const changes = new Int32Array([-3,3,-3,5,8,2,0]);
            const modes = new Uint8Array([0,0,1,1,2,3,0]);
            const r = await game.advance(x,changes,modes,35,options);
            check(r.stop==="complete" && r.spent===35 && r.completed===7 && r.calls===(grouped?5:7) &&
                x.join()==="7,-7,10,4,12,10,5","ordered add/sub and dependencies");
            for (const op of [0,1]) {
                const input = new Int32Array([1,2,op ? -2147483648 : 2147483647,3]);
                const before = input.join(), ops = new Uint8Array(4).fill(op);
                const steps = new Int32Array(4).fill(1);
                const trap = await game.advance(input,steps,ops,20,options);
                check(trap.stop==="rule" && trap.index===2 && trap.completed===3 && trap.error===6 &&
                    trap.offset===49 && trap.spent===14 && trap.calls===(grouped?2:3) &&
                    input.join()===before,"overflow rollback");
                input[2]=0;
                const fuel = await game.advance(input,steps,ops,19,options);
                check(fuel.stop==="fuel" && fuel.spent===15 && fuel.completed===3 && fuel.calls===3 &&
                    input.join()==="1,2,0,3","insufficient whole-run budget");
            }
        }
        const x = new Int32Array([1,2]), dx = new Int32Array([3,4]), modes = new Uint8Array(2);
        for (const tickTimeoutMs of [0,-1,1.5,60001,NaN,Infinity,null,"1"]) {
            let invalid = false;
            try { await game.advance(x,dx,modes,10,{tickTimeoutMs}); }
            catch (err) { invalid = err instanceof RangeError; }
            check(invalid && x.join()==="1,2","invalid tick timeout");
        }
        let rejected = false;
        try { await game.advance(x,dx,new Uint8Array([2,0]),10); }
        catch (err) { rejected = err instanceof RangeError; }
        check(rejected && x.join()==="1,2","missing predecessor");
        if (worker) {
            await verifyLateWorker();
            modes[1]=1;
            const pending = game.advance(x,dx,modes,10,{grouped:true});
            dx.fill(0);
            modes.fill(0);
            await pending;
            check(x.join()==="4,-2","snapshot");
            dx.fill(1);
            const controller = new AbortController();
            const task = game.advance(x,dx,modes,10,{grouped:true,signal:controller.signal});
            controller.abort();
            let aborted = false;
            try { await task; } catch (err) { aborted = err.name==="AbortError"; }
            check(aborted && x.join()==="4,-2","cancelled batch");
        }
    } finally { game.close(); }
}

async function verifyRows(game) {
    for (const count of [1,100,1000]) {
        for (const scenario of ["same","alternating","dependent","failure"]) {
            if (count===1 && (scenario==="alternating" || scenario==="dependent")) continue;
            const modes = Uint8Array.from({length:count}, (_,i)=>
                scenario==="alternating" ? i%2 : scenario==="dependent" && i ? 2 : 0);
            const initial = Int32Array.from({length:count}, (_,i)=>i*3);
            const delta = Int32Array.from({length:count}, (_,i)=>i%7+1);
            const failure = scenario==="failure", index = Math.floor(count/2);
            if (failure) initial[index]=2147483647;
            const expected = initial.slice();
            if (!failure) for (let i=0; i<count; i++) {
                const base = modes[i]===2 ? expected[i-1] : initial[i];
                expected[i] = base + (modes[i]===1 ? -delta[i] : delta[i]);
            }
            for (const grouped of [false,true]) {
                const x = initial.slice();
                const r = await game.advance(x,delta,modes,5*count,{grouped,tickTimeoutMs:60000});
                check(x.every((v,i)=>v===expected[i]), scenario+" positions");
                if (failure) {
                    check(r.stop==="rule" && r.completed===index+1 && r.spent===5*index+4 &&
                        r.error===6 && r.index===index && r.offset===49,"failure evidence");
                } else {
                    check(r.stop==="complete" && r.completed===count && r.spent===5*count &&
                        r.calls===(grouped && scenario==="same" ? 1 : count),scenario+" dispatch");
                }
            }
        }
    }
}

async function verifyLateWorker() {
    // Block delivery past the tick deadline, well inside the per-call limit.
    const game = await createMovement({worker:true});
    try {
        const x = new Int32Array([5,8,13]);
        const pending = game.advance(x,new Int32Array([1,2,3]),new Uint8Array([0,0,1]),15,
            {grouped:true,timeoutMs:5000,tickTimeoutMs:5});
        const until = performance.now()+10;
        while (performance.now()<until) {}
        let expired = false;
        try { await pending; } catch (err) { expired = err.name==="TimeoutError"; }
        check(expired && x.join()==="5,8,13","late Worker publication");
    } finally { game.close(); }
}
