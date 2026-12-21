import {load, batchCapacity} from "./fairyc.mjs";
import {EngineWorker} from "./client.mjs";

export const rule = "rule move_x(x: i32, dx: i32): i32 {\n    return x + dx\n}\n";
const bound = 5;

function fixed(array, type) {
    return array instanceof type && array.buffer instanceof ArrayBuffer && !array.buffer.resizable;
}

// Modes 0/1 add/subtract. Modes 2/3 use the preceding staged result as x.
export async function createMovement({worker=false, url}={}) {
    const engines = [], plans = [];
    let busy = false, closed = false;
    function close() {
        closed = true;
        if (worker) for (const engine of engines) engine.close();
        engines.length = 0;
    }
    try {
        for (const source of [rule, rule.replace("x + dx","x - dx")]) {
            const engine = worker ? new EngineWorker() : await load(url);
            engines.push(engine);
            if (worker) await engine.start();
            const plan = await engine.prepare(source, bound);
            if (plan.status !== 0 || plan.bound !== bound) throw Error("movement approval failed");
            plans.push(worker ? plan : plan.generation);
        }
    } catch (err) {
        close();
        throw err;
    }

    const staged = new Int32Array(batchCapacity), delta = new Int32Array(batchCapacity);
    const modes = new Uint8Array(batchCapacity);
    const cells = new BigInt64Array(batchCapacity*2), lanes = new Int32Array(cells.buffer);
    const events = new Uint32Array(batchCapacity*6);
    function safe(i, op) {
        const value = staged[i] + (op ? -delta[i] : delta[i]);
        return (value|0) === value;
    }

    async function advance(positions, changes, operations, budget, {grouped=false, signal, timeoutMs, tickTimeoutMs}={}) {
        if (closed || busy) throw Error(closed ? "closed" : "busy");
        if (tickTimeoutMs !== undefined && (!Number.isInteger(tickTimeoutMs) || tickTimeoutMs < 1 || tickTimeoutMs > 60000))
            throw RangeError("tickTimeoutMs must be 1..60000");
        const tickDeadline = tickTimeoutMs === undefined ? undefined : performance.now() + tickTimeoutMs;
        function checkTick() {
            signal?.throwIfAborted();
            if (closed) throw Error("closed");
            if (tickDeadline !== undefined && performance.now() >= tickDeadline)
                throw new DOMException("movement deadline exceeded", "TimeoutError");
        }
        if (!fixed(positions,Int32Array) || !fixed(changes,Int32Array) || !fixed(operations,Uint8Array) ||
            positions.buffer === changes.buffer || positions.buffer === operations.buffer)
            throw TypeError("expected fixed i32 positions separate from i32 changes and u8 operations");
        const n = positions.length;
        if (!n || n > batchCapacity || changes.length !== n || operations.length !== n ||
            !Number.isInteger(budget) || budget < 0 || budget > 0xffffffff ||
            operations[0] > 1 || operations.some(mode=>mode > 3)) throw RangeError("invalid movement");
        signal?.throwIfAborted();
        staged.set(positions);
        delta.set(changes);
        modes.set(operations);
        const options = {signal, timeoutMs, tickDeadline};
        let completed = 0, spent = 0, calls = 0;
        busy = true;
        try {
            while (completed < n) {
                if (budget-spent < bound) return {completed, spent, calls, stop:"fuel"};
                const i = completed, mode = modes[i], op = mode & 1;
                const engine = engines[op], plan = plans[op];
                let end = i+1;
                if (grouped && mode < 2 && end < n && modes[end] === mode && safe(i,op)) {
                    while (end < n && modes[end] === mode && safe(end,op)) end++;
                }
                // Once a run cannot fit, no remaining suffix of that run can fit either.
                const batch = end-i > 1 && (end-i)*bound <= budget-spent;
                if (batch) {
                    for (let j=i; j<end; j++) {
                        const k = (j-i)*4, x = staged[j], dx = delta[j];
                        lanes[k] = x;
                        lanes[k+1] = x >> 31;
                        lanes[k+2] = dx;
                        lanes[k+3] = dx >> 31;
                    }
                    checkTick();
                    const call = engine.batchInto(plan,cells.subarray(0,(end-i)*2),events,budget-spent,options);
                    const result = worker ? await call : call;
                    checkTick();
                    calls++;
                    spent += result.spent;
                    for (let j=0; j<result.completed; j++) staged[i+j] = events[j*6];
                    completed += result.completed;
                    if (result.stop !== "complete") {
                        const last = (result.completed-1)*6;
                        if (result.stop === "rule") return {completed, spent, calls, stop:"rule",
                            index:completed-1, error:events[last+4], offset:events[last+3]};
                        return {completed, spent, calls, stop:result.stop};
                    }
                } else {
                    while (completed < end) {
                        if (budget-spent < bound) return {completed, spent, calls, stop:"fuel"};
                        const j = completed, x = mode < 2 ? staged[j] : staged[j-1];
                        checkTick();
                        const call = engine.tick(plan,x,delta[j],options);
                        const result = worker ? await call : call;
                        checkTick();
                        calls++;
                        spent += result.fuel_used;
                        completed++;
                        if (result.error) return {completed, spent, calls, stop:"rule",
                            index:j, error:result.error, offset:result.offset};
                        staged[j] = result.x;
                    }
                }
            }
            checkTick();
            positions.set(staged.subarray(0,n));
            return {completed, spent, calls, stop:"complete"};
        } finally {
            busy = false;
        }
    }
    return Object.freeze({advance,close});
}
