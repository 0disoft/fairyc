import {createMovement} from "./movement.mjs";

function check(ok, label) { if (!ok) throw Error("movement: " + label); }
export async function verifyMovement(worker, url) {
    const game = await createMovement({worker,url});
    try {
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
        let rejected = false;
        try { await game.advance(x,dx,new Uint8Array([2,0]),10); }
        catch (err) { rejected = err instanceof RangeError; }
        check(rejected && x.join()==="1,2","missing predecessor");
        if (worker) {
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
