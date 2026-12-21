import {verifyMovement} from "./verify-movement.mjs";
import {verifyBatch} from "./verify-batch.mjs";
import {load} from "./fairyc.mjs";
import {rule} from "./movement.mjs";

export {rule};
export const cellCases = [0n, -1n, 0xffffffffn, 1n<<32n, (1n<<53n)+1n, -(1n<<63n), (1n<<63n)-1n, -0x76543210fedcba99n];
function check(ok, what) { if (!ok) throw Error(what); }
export async function verify(url, source=rule) {
    await verifyMovement(false,url);
    const s = await load(url);
    let denied=false;
    try { s.tick(1,10,-3); } catch (err) { denied=err.message==="tick rejected: 5"; }
    check(denied,"unapproved tick");
    const plan = s.prepare(source,5);
    check(plan.status===0 && plan.generation===1 && plan.bound===5, JSON.stringify(plan));
    await verifyBatch(s,plan.generation);
    const move=s.tick(1,10,-3), overflow=s.tick(1,2147483647,1);
    check(move.x===7 && move.fuel_used===5 && !move.error, JSON.stringify(move));
    check(overflow.x===2147483647 && overflow.error===6 && overflow.offset===49 &&
        overflow.fuel_used===4 && overflow.outcome==="trap", JSON.stringify(overflow));
    const sub=source.replace("x + dx","x - dx");
    for (const [text,fuel,status] of [[sub,4,4],["rule",5,3],[source.replace("move_x","other"),5,1]]) {
        const failed=s.prepare(text,fuel);
        check(failed.status===status && failed.generation===1 && s.tick(1,10,-3).x===7, JSON.stringify(failed));
    }
    check(s.prepare(sub,5).generation===2 && s.tick(2,10,-3).x===13, "plan replacement");
    let stale=false;
    try { s.tick(1,10,-3); } catch (err) { stale=err.message==="tick rejected: 5"; }
    check(stale,"stale plan");
    for (const n of cellCases)
        check(s.roundtrip(n)===n,"cell round trip");
    const isolated=await load(url);
    check(isolated.prepare(source,5).generation===1 && isolated.tick(1,10,-3).x===7 &&
        s.tick(2,10,-3).x===13, "independent module state");
    const staged = new Uint32Array(12).fill(123);
    const pair = new BigInt64Array([-7n,3n,1n,1n]);
    let rejected = false;
    try { s.batchInto(1,pair,staged,10); } catch (err) { rejected = err.message==="batch rejected: 5"; }
    check(rejected && staged.every(n=>n===123), "stale batch changed output");
    const fail = s.prepare("rule move_x(x: i32, dx: i32): i32 { fail Blocked }",5);
    const prefix = s.batchInto(fail.generation,pair,staged,10);
    check(prefix.stop==="rule" && prefix.completed===1 && prefix.spent===4 &&
        (staged[0]|0)===-7 && staged[1]===0xffffffff && staged[3]===41 &&
        staged[4]===40 && staged[5]===7 && staged[6]===123, "guest fail prefix");
    return [move,overflow];
}
