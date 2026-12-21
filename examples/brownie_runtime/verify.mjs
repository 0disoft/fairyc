import {Cell, load} from "./fairyc.mjs";

function equal(got, expected, label) {
    if (got !== expected) throw Error(`${label}: got ${got}, expected ${expected}`);
}

export async function verify(url) {
    const api = await load(url);
    const signed = n => BigInt.asIntN(64, n);
    const raw = n => BigInt.asUintN(64, n);
    const values = [0n, 1n, -1n, 128n, 0xffffffffn, 1n << 32n, (1n << 53n) + 1n,
        0x7fffffffffffffffn, -(1n << 63n), signed(0x89abcdef01234567n)];
    equal(api.fairy_width(), 1, "scalar dispatch");
    for (const n of [0, 1, 0x80000000, 0xffffffff])
        equal(api.fairy_word(n) >>> 0, n, "usize word");
    for (const a of values) {
        const wire = new Cell(a).toBytes();
        equal(new DataView(wire.buffer, wire.byteOffset).getBigInt64(0, true), a, "LE");
        equal(api.fairy_roundtrip(Cell.fromBytes(wire).i64), a, "round trip");
        for (const b of values) {
            equal(api.fairy_add(a,b), signed(a+b), "add");
            equal(api.fairy_sub(a,b), signed(a-b), "sub");
            equal(api.fairy_mul(a,b), signed(a*b), "mul");
            if (b !== 0n) {
                equal(api.fairy_div(a,b), signed(raw(a)/raw(b)), "div");
                equal(api.fairy_rem(a,b), signed(raw(a)%raw(b)), "rem");
            }
        }
        for (let w = 1; w <= 64; w++) {
            equal(api.fairy_extend(a,w,1), BigInt.asIntN(w,a), "sign extension");
            equal(api.fairy_extend(a,w,0), signed(BigInt.asUintN(w,a)), "zero extension");
        }
    }
    for (const [name, args] of [["div",[1n,0n]], ["rem",[1n,0n]],
        ["extend",[1n,0,1]], ["extend",[1n,65,0]], ["extend",[1n,0xffffffff,1]]]) {
        const fresh = await load(url);
        try { fresh["fairy_" + name](...args); }
        catch (error) {
            if (error instanceof WebAssembly.RuntimeError) continue;
            throw error;
        }
        throw Error("missing trap: " + name);
    }
    return {cells: values.length, pairs: values.length ** 2, widths: 64, traps: 5};
}
