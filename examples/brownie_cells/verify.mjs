import {Cell, load} from "./fairyc.mjs";

function check(condition, label) {
    if (!condition) throw Error(label);
}
function hex(bytes) {
    return Array.from(bytes, b => b.toString(16).padStart(2, "0")).join("");
}
function rejects(fn) {
    try { fn(); }
    catch (error) {
        if (error instanceof TypeError || error instanceof RangeError) return;
        throw error;
    }
    throw Error("invalid cell accepted");
}

export async function verify(url) {
    const lib = await load(url);
    const patterns = [
        0n, 1n << 31n, 1n << 32n, (1n << 53n) + 1n,
        (1n << 63n) - 1n, 1n << 63n, 0x89abcdef01234567n, (1n << 64n) - 1n,
    ];
    for (const bits of patterns) {
        // Use an unaligned slice and an independent, unsigned reference encoding.
        const wire = new Uint8Array(10);
        const ref = new DataView(wire.buffer);
        ref.setBigUint64(1, bits, true);
        const raw = wire.subarray(1, 9);
        const cell = Cell.fromBytes(raw);
        const direct = lib.fairy_echo(ref.getBigInt64(1, true));
        const joined = lib.fairy_join(cell.low, cell.high);
        const low = lib.fairy_low(cell.i64) >>> 0;
        const high = lib.fairy_high(cell.i64) >>> 0;
        check(low === ref.getUint32(1, true) && high === ref.getUint32(5, true), "word order");
        for (const result of [new Cell(direct), new Cell(joined), Cell.fromWords(low, high)])
            check(hex(result.toBytes()) === hex(raw), "round trip " + hex(raw));
    }
    const pair = new Uint8Array([10,0,0,0,0,0,0,0, 253,255,255,255,255,255,255,255]);
    const x = Cell.fromBytes(pair.subarray(0, 8));
    const delta = Cell.fromBytes(pair.subarray(8));
    const sum = new Cell(lib.fairy_add(x.i64, delta.i64));
    check(x.i64 === 10n && delta.i64 === -3n && sum.i64 === 7n, "movement");
    check(hex(sum.toBytes()) === "0700000000000000", "sum bytes");
    check(lib.fairy_add(-1n, 1n) === 0n, "unsigned wrap");
    check(lib.fairy_add(0xffffffffn, 1n) === 0x100000000n, "low word carry");
    rejects(() => Cell.fromBytes(pair));
    rejects(() => Cell.fromBytes(new Int32Array([7,20,8,8])));
    rejects(() => Cell.fromBytes(pair.subarray(0, 7)));
    rejects(() => Cell.fromWords(0x100000000, 0));
    rejects(() => Cell.fromWords(0, -1));
    rejects(() => new Cell(7));
    rejects(() => new Cell(1n << 63n));
    return {patterns: patterns.length, pair: hex(pair), sum: hex(sum.toBytes())};
}
